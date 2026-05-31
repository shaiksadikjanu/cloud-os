package apps

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	appsFile = "/home/ubuntu/.cloud-os/apps.json"
	logsDir  = "/home/ubuntu/.cloud-os/logs"
)

type App struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Command     string    `json:"command"`
	Port        int       `json:"port"`
	PID         int       `json:"pid"`
	Status      string    `json:"status"`
	StartedAt   time.Time `json:"started_at"`
	Restarts    int       `json:"restarts"`
	AutoRestart bool      `json:"auto_restart"`
	deleted     bool      // internal flag — not serialized
}

var (
	mu       sync.Mutex
	registry []*App
)

func init() {
	os.MkdirAll(logsDir, 0755)
	load()
	for _, app := range registry {
		if app.Status == "running" && !pidAlive(app.PID) {
			app.Status = "stopped"
			app.PID    = 0
		}
	}
	save()
}

func load() {
	data, err := os.ReadFile(appsFile)
	if err != nil {
		registry = []*App{}
		return
	}
	json.Unmarshal(data, &registry)
}

func save() {
	data, _ := json.MarshalIndent(registry, "", "  ")
	os.WriteFile(appsFile, data, 0644)
}

func pidAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	if err != nil {
		return false
	}
	return strings.Contains(string(data), "Name:")
}

func GetAll() []*App {
	mu.Lock()
	defer mu.Unlock()
	for _, app := range registry {
		if app.Status == "running" && !pidAlive(app.PID) {
			app.Status = "crashed"
			app.PID    = 0
			save()
		}
	}
	return registry
}

func Register(name, command string, port int, autoRestart bool) (*App, error) {
	mu.Lock()
	defer mu.Unlock()
	id  := fmt.Sprintf("app-%d", time.Now().UnixMilli())
	app := &App{
		ID:          id,
		Name:        name,
		Command:     command,
		Port:        port,
		Status:      "stopped",
		AutoRestart: autoRestart,
	}
	registry = append(registry, app)
	save()
	return app, nil
}

func Start(id string) error {
	mu.Lock()

	app := findByID(id)
	if app == nil {
		mu.Unlock()
		return fmt.Errorf("app not found")
	}
	if app.deleted {
		mu.Unlock()
		return fmt.Errorf("app deleted")
	}
	if app.Status == "running" && pidAlive(app.PID) {
		mu.Unlock()
		return fmt.Errorf("already running")
	}

	logFile := filepath.Join(logsDir, app.ID+".log")
	lf, err := os.OpenFile(logFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		mu.Unlock()
		return err
	}
	fmt.Fprintf(lf, "\n─── Started %s ───\n", time.Now().Format("2006-01-02 15:04:05"))

	parts := strings.Fields(app.Command)
	if len(parts) == 0 {
		mu.Unlock()
		lf.Close()
		return fmt.Errorf("empty command")
	}

	cmd := exec.Command(parts[0], parts[1:]...)
	cmd.Stdout = lf
	cmd.Stderr = lf
	cmd.Dir    = "/home/ubuntu"

	if err := cmd.Start(); err != nil {
		mu.Unlock()
		lf.Close()
		return err
	}

	app.PID       = cmd.Process.Pid
	app.Status    = "running"
	app.StartedAt = time.Now()
	app.Restarts++
	save()
	autoRestart := app.AutoRestart
	appID       := app.ID
	mu.Unlock()

	go func() {
		cmd.Wait()
		lf.Close()
		mu.Lock()
		cur := findByID(appID)
		if cur == nil || cur.deleted {
			mu.Unlock()
			return
		}
		if cur.Status == "running" {
			cur.Status = "crashed"
			cur.PID    = 0
			save()
		}
		shouldRestart := autoRestart && !cur.deleted
		mu.Unlock()

		if shouldRestart {
			time.Sleep(2 * time.Second)
			mu.Lock()
			cur2 := findByID(appID)
			del  := cur2 == nil || cur2.deleted
			mu.Unlock()
			if !del {
				Start(appID)
			}
		}
	}()

	return nil
}

func Stop(id string) error {
	mu.Lock()
	defer mu.Unlock()

	app := findByID(id)
	if app == nil {
		return fmt.Errorf("app not found")
	}

	// disable auto-restart before killing
	app.AutoRestart = false

	if app.PID > 0 {
		if proc, err := os.FindProcess(app.PID); err == nil {
			proc.Kill()
		}
	}
	app.Status = "stopped"
	app.PID    = 0
	save()

	logFile := filepath.Join(logsDir, app.ID+".log")
	if lf, err := os.OpenFile(logFile, os.O_APPEND|os.O_WRONLY, 0644); err == nil {
		fmt.Fprintf(lf, "─── Stopped %s ───\n", time.Now().Format("2006-01-02 15:04:05"))
		lf.Close()
	}
	return nil
}

func Delete(id string) error {
	mu.Lock()
	defer mu.Unlock()

	for i, app := range registry {
		if app.ID == id {
			// mark deleted first to stop auto-restart goroutine
			app.deleted     = true
			app.AutoRestart = false

			// kill the process
			if app.PID > 0 {
				if proc, err := os.FindProcess(app.PID); err == nil {
					proc.Kill()
				}
			}

			// remove log file
			os.Remove(filepath.Join(logsDir, app.ID+".log"))

			// remove from registry
			registry = append(registry[:i], registry[i+1:]...)
			save()
			return nil
		}
	}
	return fmt.Errorf("app not found")
}

func GetLog(id string, lines int) (string, error) {
	data, err := os.ReadFile(filepath.Join(logsDir, id+".log"))
	if err != nil {
		return "", nil
	}
	if lines <= 0 {
		return string(data), nil
	}
	all := strings.Split(string(data), "\n")
	if len(all) <= lines {
		return string(data), nil
	}
	return strings.Join(all[len(all)-lines:], "\n"), nil
}

func LogPath(id string) string {
	return filepath.Join(logsDir, id+".log")
}

func UptimeStr(app *App) string {
	if app.Status != "running" {
		return "—"
	}
	d := time.Since(app.StartedAt)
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

func findByID(id string) *App {
	for _, a := range registry {
		if a.ID == id {
			return a
		}
	}
	return nil
}
