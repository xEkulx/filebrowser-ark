package fbhttp

import (
	"net/http"
	"sort"
	"strings"

	"github.com/filebrowser/filebrowser/v2/files"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/mem"
)

type DriveInfo struct {
	Device      string  `json:"device"`
	Mountpoint  string  `json:"mountpoint"`
	Fstype      string  `json:"fstype"`
	Total       uint64  `json:"total"`
	Used        uint64  `json:"used"`
	Free        uint64  `json:"free"`
	UsedPercent float64 `json:"usedPercent"`
}

type MemoryInfo struct {
	Total       uint64  `json:"total"`
	Used        uint64  `json:"used"`
	Available   uint64  `json:"available"`
	UsedPercent float64 `json:"usedPercent"`
}

type StorageOverviewResponse struct {
	Drives  []DriveInfo `json:"drives"`
	Memory  *MemoryInfo `json:"memory,omitempty"`
	IsAdmin bool        `json:"isAdmin"`
}

var ignoredFsTypes = map[string]struct{}{
	"proc":       {},
	"sysfs":      {},
	"tmpfs":      {},
	"devtmpfs":   {},
	"devpts":     {},
	"cgroup":     {},
	"cgroup2":    {},
	"pstore":     {},
	"securityfs": {},
	"debugfs":    {},
	"tracefs":    {},
	"hugetlbfs":  {},
	"mqueue":     {},
	"fusectl":    {},
	"configfs":   {},
	"autofs":     {},
	"rpc_pipefs": {},
	"squashfs":   {},
	"nsfs":       {},
	"ramfs":      {},
	"binfmt_misc": {},
}

func isIgnoredMount(p disk.PartitionStat) bool {
	if _, skip := ignoredFsTypes[strings.ToLower(p.Fstype)]; skip {
		return true
	}
	mp := p.Mountpoint
	if strings.HasPrefix(mp, "/proc") ||
		strings.HasPrefix(mp, "/sys") ||
		strings.HasPrefix(mp, "/dev") ||
		strings.HasPrefix(mp, "/run") ||
		strings.HasPrefix(mp, "/snap") ||
		strings.HasPrefix(mp, "/etc/") {
		return true
	}
	return false
}

var storageOverviewHandler = withUser(func(w http.ResponseWriter, r *http.Request, d *data) (int, error) {
	resp := StorageOverviewResponse{
		Drives:  []DriveInfo{},
		IsAdmin: d.user.Perm.Admin,
	}

	// Non-admin users only see disk space for their own root scope so host
	// mount topology is not disclosed to unprivileged accounts.
	if !d.user.Perm.Admin {
		file, err := files.NewFileInfo(&files.FileOptions{
			Fs:         d.user.Fs,
			Path:       "/",
			Modify:     false,
			Expand:     false,
			ReadHeader: false,
			Checker:    d,
			Content:    false,
		})
		if err != nil {
			return errToStatus(err), err
		}

		usage, err := disk.UsageWithContext(r.Context(), file.RealPath())
		if err == nil && usage.Total > 0 {
			resp.Drives = append(resp.Drives, DriveInfo{
				Device:      "User Storage",
				Mountpoint:  "/",
				Fstype:      usage.Fstype,
				Total:       usage.Total,
				Used:        usage.Used,
				Free:        usage.Free,
				UsedPercent: usage.UsedPercent,
			})
		}
		return renderJSON(w, r, resp)
	}

	// Admin view: list all real mounted filesystems (including network/bind mounts).
	partitions, err := disk.PartitionsWithContext(r.Context(), true)
	if err == nil {
		seenMounts := make(map[string]struct{})
		for _, p := range partitions {
			if isIgnoredMount(p) {
				continue
			}
			if _, dup := seenMounts[p.Mountpoint]; dup {
				continue
			}
			usage, uErr := disk.UsageWithContext(r.Context(), p.Mountpoint)
			if uErr != nil || usage.Total == 0 {
				continue
			}
			seenMounts[p.Mountpoint] = struct{}{}
			resp.Drives = append(resp.Drives, DriveInfo{
				Device:      p.Device,
				Mountpoint:  p.Mountpoint,
				Fstype:      p.Fstype,
				Total:       usage.Total,
				Used:        usage.Used,
				Free:        usage.Free,
				UsedPercent: usage.UsedPercent,
			})
		}
	}

	// Fallback to server root if container filtered out all partitions.
	if len(resp.Drives) == 0 {
		if usage, uErr := disk.UsageWithContext(r.Context(), d.server.Root); uErr == nil && usage.Total > 0 {
			resp.Drives = append(resp.Drives, DriveInfo{
				Device:      "Root",
				Mountpoint:  d.server.Root,
				Fstype:      usage.Fstype,
				Total:       usage.Total,
				Used:        usage.Used,
				Free:        usage.Free,
				UsedPercent: usage.UsedPercent,
			})
		}
	}

	sort.Slice(resp.Drives, func(i, j int) bool {
		return resp.Drives[i].Mountpoint < resp.Drives[j].Mountpoint
	})

	if vm, vmErr := mem.VirtualMemoryWithContext(r.Context()); vmErr == nil && vm != nil {
		resp.Memory = &MemoryInfo{
			Total:       vm.Total,
			Used:        vm.Used,
			Available:   vm.Available,
			UsedPercent: vm.UsedPercent,
		}
	}

	return renderJSON(w, r, resp)
})
