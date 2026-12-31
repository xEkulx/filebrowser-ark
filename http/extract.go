package fbhttp

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	gopath "path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/mux"
	"github.com/mholt/archives"
	"github.com/nwaples/rardecode/v2"

	"github.com/filebrowser/filebrowser/v2/files"
)

const (
	// Security limits to protect the server against decompression bombs.
	maxExtractFiles      = 50000
	maxExtractTotalBytes = 50 * 1024 * 1024 * 1024 // 50 GiB
	maxExtractBodyBytes  = 64 * 1024               // 64 KiB for JSON options
	extractJobTTL        = 30 * time.Minute
)

type extractRequest struct {
	Destination     string `json:"destination"`
	CreateSubfolder bool   `json:"createSubfolder"`
	Overwrite       bool   `json:"overwrite"`
}

type extractResponse struct {
	JobID          string `json:"jobId,omitempty"`
	Status         string `json:"status"`
	Destination    string `json:"destination"`
	FilesExtracted int    `json:"filesExtracted"`
	BytesExtracted int64  `json:"bytesExtracted"`
	Skipped        int    `json:"skipped"`
	CurrentFile    string `json:"currentFile,omitempty"`
	Error          string `json:"error,omitempty"`
}

type extractJob struct {
	mu             sync.RWMutex
	id             string
	userID         uint
	status         string // "running", "completed", "failed", "cancelled"
	destination    string
	filesExtracted int
	bytesExtracted int64
	skipped        int
	currentFile    string
	errMsg         string
	finishedAt     time.Time
	cancel         context.CancelFunc
}

func (j *extractJob) snapshot() extractResponse {
	j.mu.RLock()
	defer j.mu.RUnlock()
	return extractResponse{
		JobID:          j.id,
		Status:         j.status,
		Destination:    j.destination,
		FilesExtracted: j.filesExtracted,
		BytesExtracted: j.bytesExtracted,
		Skipped:        j.skipped,
		CurrentFile:    j.currentFile,
		Error:          j.errMsg,
	}
}

type extractJobManager struct {
	mu   sync.RWMutex
	jobs map[string]*extractJob
}

var extractJobs = &extractJobManager{
	jobs: make(map[string]*extractJob),
}

func newJobID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (m *extractJobManager) add(job *extractJob) {
	m.mu.Lock()
	defer m.mu.Unlock()
	// Lazy cleanup of expired finished jobs.
	now := time.Now()
	for id, existing := range m.jobs {
		existing.mu.RLock()
		expired := !existing.finishedAt.IsZero() && now.Sub(existing.finishedAt) > extractJobTTL
		existing.mu.RUnlock()
		if expired {
			delete(m.jobs, id)
		}
	}
	m.jobs[job.id] = job
}

func (m *extractJobManager) get(id string, userID uint) (*extractJob, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	job, ok := m.jobs[id]
	if !ok || job.userID != userID {
		return nil, false
	}
	return job, true
}

// sanitizeArchiveEntryPath validates an archive entry path against Zip-Slip
// and path traversal attacks and returns a safe relative slash-separated path.
func sanitizeArchiveEntryPath(name string) (string, error) {
	if name == "" {
		return "", nil
	}
	norm := strings.ReplaceAll(name, "\\", "/")
	if len(norm) >= 2 && norm[1] == ':' {
		return "", fmt.Errorf("unsafe archive entry path with drive letter: %q", name)
	}
	norm = strings.TrimLeft(norm, "/")
	if norm == "" {
		return "", nil
	}

	for _, seg := range strings.Split(norm, "/") {
		if seg == ".." {
			return "", fmt.Errorf("unsafe archive entry path traversal: %q", name)
		}
	}

	cleaned := gopath.Clean(norm)
	if cleaned == "." || cleaned == "" {
		return "", nil
	}
	if cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
		return "", fmt.Errorf("unsafe archive entry path: %q", name)
	}

	return cleaned, nil
}

// archiveBaseName strips known archive extensions to build a clean subfolder name.
func archiveBaseName(filename string) string {
	lower := strings.ToLower(filename)
	compoundExts := []string{
		".tar.gz", ".tar.bz2", ".tar.xz", ".tar.zst",
		".tar.lz4", ".tar.br", ".tar.sz", ".tar.lz",
		".part1.rar", ".part01.rar", ".part001.rar",
	}
	for _, ext := range compoundExts {
		if strings.HasSuffix(lower, ext) {
			return filename[:len(filename)-len(ext)]
		}
	}
	ext := filepath.Ext(filename)
	if ext != "" && len(ext) < len(filename) {
		return filename[:len(filename)-len(ext)]
	}
	return filename + "_extracted"
}

var extractHandler = withUser(func(w http.ResponseWriter, r *http.Request, d *data) (int, error) {
	if !d.user.Perm.Create {
		return http.StatusForbidden, nil
	}

	sourcePath := slashClean(r.URL.Path)
	if !d.Check(sourcePath) {
		return http.StatusForbidden, nil
	}

	req := extractRequest{}
	if r.Body != nil {
		r.Body = http.MaxBytesReader(w, r.Body, maxExtractBodyBytes)
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			return http.StatusBadRequest, fmt.Errorf("invalid extract request body: %w", err)
		}
	}

	if req.Overwrite && !d.user.Perm.Modify {
		return http.StatusForbidden, nil
	}

	fileInfo, err := files.NewFileInfo(&files.FileOptions{
		Fs:         d.user.Fs,
		Path:       sourcePath,
		Modify:     d.user.Perm.Modify,
		Expand:     false,
		ReadHeader: false,
		Checker:    d,
		Content:    false,
	})
	if err != nil {
		return errToStatus(err), err
	}
	if fileInfo.IsDir {
		return http.StatusBadRequest, errors.New("cannot extract a directory")
	}

	destDir := req.Destination
	if destDir == "" {
		destDir = gopath.Dir(sourcePath)
	}
	destDir = slashClean(destDir)

	if req.CreateSubfolder {
		subName := archiveBaseName(gopath.Base(sourcePath))
		destDir = gopath.Join(destDir, subName)
	}

	if !d.Check(destDir) {
		return http.StatusForbidden, nil
	}

	if err := d.user.Fs.MkdirAll(destDir, d.settings.DirMode); err != nil {
		return errToStatus(err), err
	}

	// Capture a snapshot of data needed by the background goroutine so the
	// extraction runs asynchronously and never hits Cloudflare / reverse-proxy
	// HTTP gateway timeouts (504).
	jobCtx, cancel := context.WithCancel(context.Background())
	job := &extractJob{
		id:          newJobID(),
		userID:      d.user.ID,
		status:      "running",
		destination: destDir,
		cancel:      cancel,
	}
	extractJobs.add(job)

	jobData := &data{
		settings:      d.settings,
		server:        d.server,
		user:          d.user,
		checkerPrefix: d.checkerPrefix,
	}
	realSourcePath := fileInfo.RealPath()

	go runExtractJob(jobCtx, job, jobData, sourcePath, realSourcePath, destDir, req.Overwrite)

	w.WriteHeader(http.StatusAccepted)
	return renderJSON(w, r, job.snapshot())
})

var extractJobGetHandler = withUser(func(w http.ResponseWriter, r *http.Request, d *data) (int, error) {
	id := mux.Vars(r)["id"]
	job, ok := extractJobs.get(id, d.user.ID)
	if !ok {
		return http.StatusNotFound, errors.New("extract job not found")
	}
	return renderJSON(w, r, job.snapshot())
})

var extractJobCancelHandler = withUser(func(w http.ResponseWriter, r *http.Request, d *data) (int, error) {
	id := mux.Vars(r)["id"]
	job, ok := extractJobs.get(id, d.user.ID)
	if !ok {
		return http.StatusNotFound, errors.New("extract job not found")
	}
	job.cancel()
	job.mu.Lock()
	if job.status == "running" {
		job.status = "cancelled"
		job.finishedAt = time.Now()
	}
	job.mu.Unlock()
	return renderJSON(w, r, job.snapshot())
})

func runExtractJob(
	ctx context.Context,
	job *extractJob,
	d *data,
	sourcePath string,
	realSourcePath string,
	destDir string,
	overwrite bool,
) {
	defer func() {
		job.cancel()
		job.mu.Lock()
		if job.finishedAt.IsZero() {
			job.finishedAt = time.Now()
		}
		job.mu.Unlock()
	}()

	var err error
	if strings.EqualFold(filepath.Ext(sourcePath), ".rar") && realSourcePath != "" {
		// Use rardecode.OpenReader with real filesystem path so multi-volume
		// scene RAR sets (.rar + .r00, .r01, ... / .part1.rar, .part2.rar)
		// extract across all volumes seamlessly.
		err = extractRarArchive(ctx, job, d, realSourcePath, destDir, overwrite)
	} else {
		err = extractGenericArchive(ctx, job, d, sourcePath, destDir, overwrite)
	}

	job.mu.Lock()
	defer job.mu.Unlock()
	job.currentFile = ""
	job.finishedAt = time.Now()
	if err != nil {
		if errors.Is(err, context.Canceled) || ctx.Err() != nil {
			job.status = "cancelled"
		} else {
			job.status = "failed"
			job.errMsg = err.Error()
		}
	} else if job.status == "running" {
		job.status = "completed"
	}
}

func extractRarArchive(
	ctx context.Context,
	job *extractJob,
	d *data,
	realSourcePath string,
	destDir string,
	overwrite bool,
) error {
	rr, err := rardecode.OpenReader(realSourcePath)
	if err != nil {
		return fmt.Errorf("failed to open RAR archive: %w", err)
	}
	defer rr.Close()

	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		hdr, nextErr := rr.Next()
		if errors.Is(nextErr, io.EOF) {
			return nil
		}
		if nextErr != nil {
			return fmt.Errorf("RAR extraction failed: %w", nextErr)
		}

		mode := hdr.Mode()
		if mode&os.ModeSymlink != 0 || (mode&(os.ModeDevice|os.ModeCharDevice|os.ModeNamedPipe|os.ModeSocket)) != 0 {
			job.mu.Lock()
			job.skipped++
			job.mu.Unlock()
			continue
		}

		relPath, pathErr := sanitizeArchiveEntryPath(hdr.Name)
		if pathErr != nil {
			return pathErr
		}
		if relPath == "" {
			continue
		}

		targetPath := gopath.Join(destDir, relPath)
		if destDir != "/" && targetPath != destDir && !strings.HasPrefix(targetPath, destDir+"/") {
			return fmt.Errorf("archive entry escapes destination directory: %q", hdr.Name)
		}

		if !d.Check(targetPath) {
			job.mu.Lock()
			job.skipped++
			job.mu.Unlock()
			continue
		}

		if hdr.IsDir {
			if mkErr := d.user.Fs.MkdirAll(targetPath, d.settings.DirMode); mkErr != nil {
				return mkErr
			}
			continue
		}

		job.mu.RLock()
		count := job.filesExtracted
		job.mu.RUnlock()
		if count >= maxExtractFiles {
			return fmt.Errorf("archive exceeds maximum allowed file count (%d)", maxExtractFiles)
		}

		if parent := gopath.Dir(targetPath); parent != "." && parent != "/" {
			if mkErr := d.user.Fs.MkdirAll(parent, d.settings.DirMode); mkErr != nil {
				return mkErr
			}
		}

		if !overwrite {
			if _, statErr := d.user.Fs.Stat(targetPath); statErr == nil {
				job.mu.Lock()
				job.skipped++
				job.mu.Unlock()
				continue
			}
		}

		job.mu.Lock()
		job.currentFile = gopath.Base(relPath)
		job.mu.Unlock()

		if _, writeErr := writeExtractedFileWithProgress(ctx, d, targetPath, rr, job); writeErr != nil {
			return writeErr
		}

		job.mu.Lock()
		job.filesExtracted++
		job.mu.Unlock()
	}
}

func extractGenericArchive(
	ctx context.Context,
	job *extractJob,
	d *data,
	sourcePath string,
	destDir string,
	overwrite bool,
) error {
	srcFile, err := d.user.Fs.Open(sourcePath)
	if err != nil {
		return err
	}
	defer srcFile.Close()

	format, stream, err := archives.Identify(ctx, gopath.Base(sourcePath), srcFile)
	if err != nil {
		return fmt.Errorf("unsupported or unrecognized archive format: %w", err)
	}

	switch fmtImpl := format.(type) {
	case archives.Extractor:
		return fmtImpl.Extract(ctx, stream, func(ctx context.Context, f archives.FileInfo) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}

			mode := f.Mode()
			if mode&os.ModeSymlink != 0 || (mode&(os.ModeDevice|os.ModeCharDevice|os.ModeNamedPipe|os.ModeSocket)) != 0 {
				job.mu.Lock()
				job.skipped++
				job.mu.Unlock()
				return nil
			}

			relPath, pathErr := sanitizeArchiveEntryPath(f.NameInArchive)
			if pathErr != nil {
				return pathErr
			}
			if relPath == "" {
				return nil
			}

			targetPath := gopath.Join(destDir, relPath)
			if destDir != "/" && targetPath != destDir && !strings.HasPrefix(targetPath, destDir+"/") {
				return fmt.Errorf("archive entry escapes destination directory: %q", f.NameInArchive)
			}

			if !d.Check(targetPath) {
				job.mu.Lock()
				job.skipped++
				job.mu.Unlock()
				return nil
			}

			if f.IsDir() {
				return d.user.Fs.MkdirAll(targetPath, d.settings.DirMode)
			}

			job.mu.RLock()
			count := job.filesExtracted
			job.mu.RUnlock()
			if count >= maxExtractFiles {
				return fmt.Errorf("archive exceeds maximum allowed file count (%d)", maxExtractFiles)
			}

			if parent := gopath.Dir(targetPath); parent != "." && parent != "/" {
				if mkErr := d.user.Fs.MkdirAll(parent, d.settings.DirMode); mkErr != nil {
					return mkErr
				}
			}

			if !overwrite {
				if _, statErr := d.user.Fs.Stat(targetPath); statErr == nil {
					job.mu.Lock()
					job.skipped++
					job.mu.Unlock()
					return nil
				}
			}

			job.mu.Lock()
			job.currentFile = gopath.Base(relPath)
			job.mu.Unlock()

			rc, openErr := f.Open()
			if openErr != nil {
				return openErr
			}
			defer rc.Close()

			if _, writeErr := writeExtractedFileWithProgress(ctx, d, targetPath, rc, job); writeErr != nil {
				return writeErr
			}

			job.mu.Lock()
			job.filesExtracted++
			job.mu.Unlock()
			return nil
		})

	case archives.Decompressor:
		rc, openErr := fmtImpl.OpenReader(stream)
		if openErr != nil {
			return fmt.Errorf("failed to open compressed stream: %w", openErr)
		}
		defer rc.Close()

		outName := archiveBaseName(gopath.Base(sourcePath))
		targetPath := gopath.Join(destDir, outName)
		if !d.Check(targetPath) {
			return os.ErrPermission
		}
		if !overwrite {
			if _, statErr := d.user.Fs.Stat(targetPath); statErr == nil {
				job.mu.Lock()
				job.skipped++
				job.mu.Unlock()
				return nil
			}
		}

		job.mu.Lock()
		job.currentFile = outName
		job.mu.Unlock()

		if _, writeErr := writeExtractedFileWithProgress(ctx, d, targetPath, rc, job); writeErr != nil {
			return fmt.Errorf("decompression failed: %w", writeErr)
		}

		job.mu.Lock()
		job.filesExtracted = 1
		job.mu.Unlock()
		return nil

	default:
		return errors.New("archive format does not support extraction")
	}
}

type progressWriter struct {
	ctx context.Context
	w   io.Writer
	job *extractJob
}

func (pw *progressWriter) Write(p []byte) (int, error) {
	if pw.ctx.Err() != nil {
		return 0, pw.ctx.Err()
	}
	n, err := pw.w.Write(p)
	if n > 0 {
		pw.job.mu.Lock()
		pw.job.bytesExtracted += int64(n)
		pw.job.mu.Unlock()
	}
	return n, err
}

func writeExtractedFileWithProgress(
	ctx context.Context,
	d *data,
	targetPath string,
	rc io.Reader,
	job *extractJob,
) (int64, error) {
	job.mu.RLock()
	currentTotal := job.bytesExtracted
	job.mu.RUnlock()

	remaining := maxExtractTotalBytes - currentTotal
	if remaining <= 0 {
		return 0, fmt.Errorf("archive exceeds maximum allowed extracted size (%d bytes)", maxExtractTotalBytes)
	}

	out, err := d.user.Fs.OpenFile(targetPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, d.settings.FileMode)
	if err != nil {
		return 0, err
	}

	pw := &progressWriter{ctx: ctx, w: out, job: job}
	limited := io.LimitReader(rc, remaining+1)
	n, copyErr := io.Copy(pw, limited)
	closeErr := out.Close()

	if copyErr != nil {
		_ = d.user.Fs.Remove(targetPath)
		return n, copyErr
	}
	if closeErr != nil {
		return n, closeErr
	}
	if n > remaining {
		_ = d.user.Fs.Remove(targetPath)
		return n, fmt.Errorf("archive exceeds maximum allowed extracted size (%d bytes)", maxExtractTotalBytes)
	}

	_ = d.user.Fs.Chmod(targetPath, fs.FileMode(d.settings.FileMode))
	return n, nil
}
