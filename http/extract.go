package fbhttp

import (
	"context"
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

	"github.com/mholt/archives"
)

const (
	// Security limits to protect the server against decompression bombs.
	maxExtractFiles      = 50000
	maxExtractTotalBytes = 50 * 1024 * 1024 * 1024 // 50 GiB
	maxExtractBodyBytes  = 64 * 1024               // 64 KiB for JSON options
)

type extractRequest struct {
	Destination     string `json:"destination"`
	CreateSubfolder bool   `json:"createSubfolder"`
	Overwrite       bool   `json:"overwrite"`
}

type extractResponse struct {
	Destination    string `json:"destination"`
	FilesExtracted int    `json:"filesExtracted"`
	BytesExtracted int64  `json:"bytesExtracted"`
	Skipped        int    `json:"skipped"`
}

// sanitizeArchiveEntryPath validates an archive entry path against Zip-Slip
// and path traversal attacks and returns a safe relative slash-separated path.
func sanitizeArchiveEntryPath(name string) (string, error) {
	if name == "" {
		return "", nil
	}
	// Normalize Windows separators to POSIX slashes.
	norm := strings.ReplaceAll(name, "\\", "/")
	// Reject Windows drive letters like "C:/...".
	if len(norm) >= 2 && norm[1] == ':' {
		return "", fmt.Errorf("unsafe archive entry path with drive letter: %q", name)
	}
	// Strip leading slashes so absolute archive entries cannot escape root.
	norm = strings.TrimLeft(norm, "/")
	if norm == "" {
		return "", nil
	}

	// Reject any segment that is ".." before cleaning.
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

	info, err := d.user.Fs.Stat(sourcePath)
	if err != nil {
		return errToStatus(err), err
	}
	if info.IsDir() {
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

	srcFile, err := d.user.Fs.Open(sourcePath)
	if err != nil {
		return errToStatus(err), err
	}
	defer srcFile.Close()

	format, stream, err := archives.Identify(r.Context(), gopath.Base(sourcePath), srcFile)
	if err != nil {
		return http.StatusBadRequest, fmt.Errorf("unsupported or unrecognized archive format: %w", err)
	}

	resp := extractResponse{
		Destination: destDir,
	}

	switch fmtImpl := format.(type) {
	case archives.Extractor:
		err = fmtImpl.Extract(r.Context(), stream, func(ctx context.Context, f archives.FileInfo) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}

			// Skip symlinks and special device files to prevent scope escape.
			mode := f.Mode()
			if mode&os.ModeSymlink != 0 || (mode&(os.ModeDevice|os.ModeCharDevice|os.ModeNamedPipe|os.ModeSocket)) != 0 {
				resp.Skipped++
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
			// Final defense-in-depth boundary check.
			if destDir != "/" && targetPath != destDir && !strings.HasPrefix(targetPath, destDir+"/") {
				return fmt.Errorf("archive entry escapes destination directory: %q", f.NameInArchive)
			}

			if !d.Check(targetPath) {
				resp.Skipped++
				return nil
			}

			if f.IsDir() {
				return d.user.Fs.MkdirAll(targetPath, d.settings.DirMode)
			}

			if resp.FilesExtracted >= maxExtractFiles {
				return fmt.Errorf("archive exceeds maximum allowed file count (%d)", maxExtractFiles)
			}

			// Ensure parent directory exists.
			if parent := gopath.Dir(targetPath); parent != "." && parent != "/" {
				if mkErr := d.user.Fs.MkdirAll(parent, d.settings.DirMode); mkErr != nil {
					return mkErr
				}
			}

			if !req.Overwrite {
				if _, statErr := d.user.Fs.Stat(targetPath); statErr == nil {
					resp.Skipped++
					return nil
				}
			}

			rc, openErr := f.Open()
			if openErr != nil {
				return openErr
			}
			defer rc.Close()

			written, writeErr := writeExtractedFile(d, targetPath, rc, &resp.BytesExtracted)
			if writeErr != nil {
				return writeErr
			}
			_ = written
			resp.FilesExtracted++
			return nil
		})
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return 0, err
			}
			return http.StatusBadRequest, fmt.Errorf("extraction failed: %w", err)
		}

	case archives.Decompressor:
		// Single compressed file (e.g., .gz, .bz2, .xz, .zst).
		rc, openErr := fmtImpl.OpenReader(stream)
		if openErr != nil {
			return http.StatusBadRequest, fmt.Errorf("failed to open compressed stream: %w", openErr)
		}
		defer rc.Close()

		outName := archiveBaseName(gopath.Base(sourcePath))
		targetPath := gopath.Join(destDir, outName)
		if !d.Check(targetPath) {
			return http.StatusForbidden, nil
		}
		if !req.Overwrite {
			if _, statErr := d.user.Fs.Stat(targetPath); statErr == nil {
				resp.Skipped++
				return renderJSON(w, r, resp)
			}
		}

		if _, writeErr := writeExtractedFile(d, targetPath, rc, &resp.BytesExtracted); writeErr != nil {
			return http.StatusBadRequest, fmt.Errorf("decompression failed: %w", writeErr)
		}
		resp.FilesExtracted = 1

	default:
		return http.StatusBadRequest, errors.New("archive format does not support extraction")
	}

	return renderJSON(w, r, resp)
})

func writeExtractedFile(d *data, targetPath string, rc io.Reader, totalBytes *int64) (int64, error) {
	remaining := maxExtractTotalBytes - *totalBytes
	if remaining <= 0 {
		return 0, fmt.Errorf("archive exceeds maximum allowed extracted size (%d bytes)", maxExtractTotalBytes)
	}

	out, err := d.user.Fs.OpenFile(targetPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, d.settings.FileMode)
	if err != nil {
		return 0, err
	}

	// Read up to remaining+1 bytes so we can detect if the limit was exceeded.
	limited := io.LimitReader(rc, remaining+1)
	n, copyErr := io.Copy(out, limited)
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

	*totalBytes += n
	// Best-effort ensure permissions match settings.FileMode on POSIX.
	_ = d.user.Fs.Chmod(targetPath, fs.FileMode(d.settings.FileMode))
	return n, nil
}
