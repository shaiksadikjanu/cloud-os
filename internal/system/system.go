package system

import (
	"encoding/json"
	"net/http"
	"os"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/shaiksadikjanu-cmd/cloud-os/internal/auth"
)

type Stats struct {
	CPUUsage  float64 `json:"cpu_usage"`
	RAMUsed   uint64  `json:"ram_used"`
	RAMTotal  uint64  `json:"ram_total"`
	DiskUsed  uint64  `json:"disk_used"`
	DiskTotal uint64  `json:"disk_total"`
	Uptime    string  `json:"uptime"`
	GoVersion string  `json:"go_version"`
	OS        string  `json:"os"`
	Hostname  string  `json:"hostname"`
}

func readMemInfo() (used, total uint64) {
	data, _ := os.ReadFile("/proc/meminfo")
	vals := map[string]uint64{}
	for _, line := range strings.Split(string(data), "\n") {
		parts := strings.Fields(line)
		if len(parts) >= 2 {
			key := strings.TrimSuffix(parts[0], ":")
			val, _ := strconv.ParseUint(parts[1], 10, 64)
			vals[key] = val * 1024
		}
	}
	total = vals["MemTotal"]
	used  = total - vals["MemAvailable"]
	return
}

func readDiskInfo() (used, total uint64) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs("/", &stat); err != nil {
		return
	}
	total = stat.Blocks * uint64(stat.Bsize)
	used  = total - (stat.Bavail * uint64(stat.Bsize))
	return
}

func readUptime() string {
	data, _ := os.ReadFile("/proc/uptime")
	parts := strings.Fields(string(data))
	if len(parts) == 0 {
		return "unknown"
	}
	secs, _ := strconv.ParseFloat(parts[0], 64)
	d := time.Duration(secs) * time.Second
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	s := int(d.Seconds()) % 60
	if h > 0 {
		return strconv.Itoa(h) + "h " + strconv.Itoa(m) + "m"
	}
	if m > 0 {
		return strconv.Itoa(m) + "m " + strconv.Itoa(s) + "s"
	}
	return strconv.Itoa(s) + "s"
}

// CPU usage — read /proc/stat twice with 500ms gap
func readCPUUsage() float64 {
	read := func() (idle, total uint64) {
		data, _ := os.ReadFile("/proc/stat")
		line := strings.Split(string(data), "\n")[0]
		fields := strings.Fields(line)[1:]
		for i, f := range fields {
			v, _ := strconv.ParseUint(f, 10, 64)
			total += v
			if i == 3 {
				idle = v
			}
		}
		return
	}
	idle1, total1 := read()
	time.Sleep(200 * time.Millisecond)
	idle2, total2 := read()
	idleDiff  := float64(idle2 - idle1)
	totalDiff := float64(total2 - total1)
	if totalDiff == 0 {
		return 0
	}
	return (1 - idleDiff/totalDiff) * 100
}

func HandleStats(w http.ResponseWriter, r *http.Request) {
	if !auth.Validate(r) {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	ramUsed, ramTotal   := readMemInfo()
	diskUsed, diskTotal := readDiskInfo()
	hostname, _         := os.Hostname()

	stats := Stats{
		CPUUsage:  readCPUUsage(),
		RAMUsed:   ramUsed,
		RAMTotal:  ramTotal,
		DiskUsed:  diskUsed,
		DiskTotal: diskTotal,
		Uptime:    readUptime(),
		GoVersion: runtime.Version(),
		OS:        "Ubuntu 24.04 LTS",
		Hostname:  hostname,
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(stats)
}
