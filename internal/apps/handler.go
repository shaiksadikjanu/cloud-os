package apps

import (
	"encoding/json"
	"net/http"
	"os"
	"time"

	"github.com/gorilla/websocket"
	"github.com/shaiksadikjanu-cmd/cloud-os/internal/auth"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

type AppResponse struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Command     string `json:"command"`
	Port        int    `json:"port"`
	PID         int    `json:"pid"`
	Status      string `json:"status"`
	Uptime      string `json:"uptime"`
	Restarts    int    `json:"restarts"`
	AutoRestart bool   `json:"auto_restart"`
	StartedAt   string `json:"started_at"`
}

func toResponse(app *App) AppResponse {
	return AppResponse{
		ID:          app.ID,
		Name:        app.Name,
		Command:     app.Command,
		Port:        app.Port,
		PID:         app.PID,
		Status:      app.Status,
		Uptime:      UptimeStr(app),
		Restarts:    app.Restarts,
		AutoRestart: app.AutoRestart,
		StartedAt:   app.StartedAt.Format(time.RFC3339),
	}
}

func HandleList(w http.ResponseWriter, r *http.Request) {
	if !auth.Validate(r) {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	apps := GetAll()
	var res []AppResponse
	for _, a := range apps {
		res = append(res, toResponse(a))
	}
	if res == nil {
		res = []AppResponse{}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(res)
}

func HandleRegister(w http.ResponseWriter, r *http.Request) {
	if !auth.Validate(r) {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	var req struct {
		Name        string `json:"name"`
		Command     string `json:"command"`
		Port        int    `json:"port"`
		AutoRestart bool   `json:"auto_restart"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}
	if req.Name == "" || req.Command == "" {
		http.Error(w, "Name and command required", http.StatusBadRequest)
		return
	}
	app, err := Register(req.Name, req.Command, req.Port, req.AutoRestart)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(toResponse(app))
}

func HandleStart(w http.ResponseWriter, r *http.Request) {
	if !auth.Validate(r) {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	id := r.URL.Query().Get("id")
	if err := Start(id); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func HandleStop(w http.ResponseWriter, r *http.Request) {
	if !auth.Validate(r) {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	id := r.URL.Query().Get("id")
	if err := Stop(id); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func HandleDelete(w http.ResponseWriter, r *http.Request) {
	if !auth.Validate(r) {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	id := r.URL.Query().Get("id")
	if err := Delete(id); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func HandleLogs(w http.ResponseWriter, r *http.Request) {
	if !auth.Validate(r) {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	id := r.URL.Query().Get("id")
	if id == "" {
		http.Error(w, "id required", http.StatusBadRequest)
		return
	}

	// WebSocket log streaming
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	logPath := LogPath(id)

	// send existing log content first
	existing, _ := GetLog(id, 200)
	if existing != "" {
		conn.WriteMessage(websocket.TextMessage, []byte(existing))
	}

	// tail the file — poll every 500ms for new content
	var offset int64
	if info, err := os.Stat(logPath); err == nil {
		offset = info.Size()
		// rewind to send last portion
		if offset > 8192 {
			offset -= 8192
		} else {
			offset = 0
		}
	}

	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	for range ticker.C {
		f, err := os.Open(logPath)
		if err != nil {
			continue
		}
		f.Seek(offset, 0)
		buf := make([]byte, 4096)
		n, _ := f.Read(buf)
		f.Close()
		if n > 0 {
			offset += int64(n)
			if err := conn.WriteMessage(websocket.TextMessage, buf[:n]); err != nil {
				return
			}
		}
		// check client still connected
		if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil {
			return
		}
	}
}
