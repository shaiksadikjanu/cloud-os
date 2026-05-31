package system

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/shaiksadikjanu-cmd/cloud-os/internal/auth"
)

type Process struct {
	PID     int    `json:"pid"`
	Name    string `json:"name"`
	Port    int    `json:"port"`
	CPU     string `json:"cpu"`
	RAM     string `json:"ram"`
	Command string `json:"command"`
	Status  string `json:"status"`
}

// ports that belong to the system — never show these
var systemPorts = map[int]bool{
	22: true, 53: true, 68: true, 123: true,
	443: true, 25: true, 587: true,
}

func HandleProcesses(w http.ResponseWriter, r *http.Request) {
	if !auth.Validate(r) {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	procs := getProcessesOnPorts()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(procs)
}

func getProcessesOnPorts() []Process {
	out, err := exec.Command("ss", "-tlnp").Output()
	if err != nil {
		return nil
	}

	var result []Process
	seen := map[int]bool{}

	for _, line := range strings.Split(string(out), "\n") {
		if !strings.Contains(line, "LISTEN") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}

		addrField := fields[3]
		colonIdx  := strings.LastIndex(addrField, ":")
		if colonIdx == -1 {
			continue
		}
		portStr := addrField[colonIdx+1:]
		port, err := strconv.Atoi(portStr)
		if err != nil {
			continue
		}

		// skip system ports and already seen
		if systemPorts[port] || seen[port] {
			continue
		}
		seen[port] = true

		// extract PID and name
		pid  := 0
		name := ""
		for _, f := range fields {
			if !strings.Contains(f, "pid=") {
				continue
			}
			if pidIdx := strings.Index(f, "pid="); pidIdx != -1 {
				rest := f[pidIdx+4:]
				end  := strings.IndexAny(rest, ",)")
				if end != -1 {
					pid, _ = strconv.Atoi(rest[:end])
				}
			}
			if nameIdx := strings.Index(f, `("`); nameIdx != -1 {
				rest := f[nameIdx+2:]
				end  := strings.Index(rest, `"`)
				if end != -1 {
					name = rest[:end]
				}
			}
		}

		// skip entries with no PID — system/kernel processes
		if pid == 0 {
			continue
		}

		cmd := getCommand(pid)
		_, ram := getProcStats(pid)

		result = append(result, Process{
			PID:     pid,
			Name:    name,
			Port:    port,
			CPU:     "—",
			RAM:     ram,
			Command: cmd,
			Status:  "running",
		})
	}
	return result
}

func getCommand(pid int) string {
	if pid == 0 {
		return ""
	}
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/cmdline")
	if err != nil {
		return ""
	}
	parts := strings.Split(string(data), "\x00")
	cmd   := strings.Join(parts, " ")
	if len(cmd) > 60 {
		cmd = cmd[:60] + "…"
	}
	return strings.TrimSpace(cmd)
}

func getProcStats(pid int) (cpu, ram string) {
	if pid == 0 {
		return "—", "—"
	}
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/status")
	if err != nil {
		return "—", "—"
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "VmRSS:") {
			parts := strings.Fields(line)
			if len(parts) >= 2 {
				kb, _ := strconv.ParseUint(parts[1], 10, 64)
				ram    = strconv.FormatUint(kb/1024, 10) + " MB"
			}
		}
	}
	cpu = "—"
	return
}

func HandleKill(w http.ResponseWriter, r *http.Request) {
	if !auth.Validate(r) {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	pidStr := r.URL.Query().Get("pid")
	pid, err := strconv.Atoi(pidStr)
	if err != nil || pid <= 0 {
		http.Error(w, "Invalid PID", http.StatusBadRequest)
		return
	}
	selfPID := os.Getpid()
	if pid == selfPID || pid == 1 {
		http.Error(w, "Cannot kill this process", http.StatusForbidden)
		return
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		http.Error(w, "Process not found", http.StatusNotFound)
		return
	}
	if err := proc.Kill(); err != nil {
		http.Error(w, "Failed to kill: "+err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
}
