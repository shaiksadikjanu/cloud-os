package fs

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/shaiksadikjanu-cmd/cloud-os/internal/auth"
)

const root = "/home/ubuntu"

func safePath(reqPath string) (string, bool) {
	if reqPath == "" {
		reqPath = "/"
	}
	full := filepath.Join(root, filepath.Clean("/"+reqPath))
	if !strings.HasPrefix(full, root) {
		return "", false
	}
	return full, true
}

type Entry struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	IsDir   bool   `json:"is_dir"`
	Size    int64  `json:"size"`
	ModTime string `json:"mod_time"`
	Mode    string `json:"mode"`
}

func HandleList(w http.ResponseWriter, r *http.Request) {
	if !auth.Validate(r) {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	reqPath := r.URL.Query().Get("path")
	full, ok := safePath(reqPath)
	if !ok {
		http.Error(w, "Invalid path", http.StatusBadRequest)
		return
	}
	entries, err := os.ReadDir(full)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	var result []Entry
	for _, e := range entries {
		info, _ := e.Info()
		relPath := filepath.Join(reqPath, e.Name())
		result = append(result, Entry{
			Name:    e.Name(),
			Path:    relPath,
			IsDir:   e.IsDir(),
			Size:    info.Size(),
			ModTime: info.ModTime().Format(time.RFC3339),
			Mode:    info.Mode().String(),
		})
	}
	// dirs first, then files, both alphabetical
	sort.Slice(result, func(i, j int) bool {
		if result[i].IsDir != result[j].IsDir {
			return result[i].IsDir
		}
		return result[i].Name < result[j].Name
	})
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

func HandleRead(w http.ResponseWriter, r *http.Request) {
	if !auth.Validate(r) {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	reqPath := r.URL.Query().Get("path")
	full, ok := safePath(reqPath)
	if !ok {
		http.Error(w, "Invalid path", http.StatusBadRequest)
		return
	}
	info, err := os.Stat(full)
	if err != nil {
		http.Error(w, "Not found", http.StatusNotFound)
		return
	}
	if info.IsDir() {
		http.Error(w, "Is a directory", http.StatusBadRequest)
		return
	}
	if info.Size() > 2*1024*1024 {
		http.Error(w, "File too large to preview (max 2MB)", http.StatusRequestEntityTooLarge)
		return
	}
	data, err := os.ReadFile(full)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Write(data)
}

func HandleWrite(w http.ResponseWriter, r *http.Request) {
	if !auth.Validate(r) {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	reqPath := r.URL.Query().Get("path")
	full, ok := safePath(reqPath)
	if !ok {
		http.Error(w, "Invalid path", http.StatusBadRequest)
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := os.WriteFile(full, body, 0644); err != nil {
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
	reqPath := r.URL.Query().Get("path")
	full, ok := safePath(reqPath)
	if !ok {
		http.Error(w, "Invalid path", http.StatusBadRequest)
		return
	}
	if full == root {
		http.Error(w, "Cannot delete root", http.StatusBadRequest)
		return
	}
	if err := os.RemoveAll(full); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func HandleMkdir(w http.ResponseWriter, r *http.Request) {
	if !auth.Validate(r) {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	reqPath := r.URL.Query().Get("path")
	full, ok := safePath(reqPath)
	if !ok {
		http.Error(w, "Invalid path", http.StatusBadRequest)
		return
	}
	if err := os.MkdirAll(full, 0755); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func HandleRename(w http.ResponseWriter, r *http.Request) {
	if !auth.Validate(r) {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	oldPath := r.URL.Query().Get("path")
	newName := r.URL.Query().Get("name")
	fullOld, ok := safePath(oldPath)
	if !ok {
		http.Error(w, "Invalid path", http.StatusBadRequest)
		return
	}
	fullNew := filepath.Join(filepath.Dir(fullOld), newName)
	if !strings.HasPrefix(fullNew, root) {
		http.Error(w, "Invalid name", http.StatusBadRequest)
		return
	}
	if err := os.Rename(fullOld, fullNew); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func HandleUpload(w http.ResponseWriter, r *http.Request) {
	if !auth.Validate(r) {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	reqPath := r.URL.Query().Get("path")
	full, ok := safePath(reqPath)
	if !ok {
		http.Error(w, "Invalid path", http.StatusBadRequest)
		return
	}
	r.ParseMultipartForm(32 << 20)
	file, header, err := r.FormFile("file")
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	defer file.Close()
	dst, err := os.Create(filepath.Join(full, header.Filename))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer dst.Close()
	io.Copy(dst, file)
	w.WriteHeader(http.StatusOK)
}

func HandleCreate(w http.ResponseWriter, r *http.Request) {
	if !auth.Validate(r) {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	reqPath := r.URL.Query().Get("path")
	full, ok := safePath(reqPath)
	if !ok {
		http.Error(w, "Invalid path", http.StatusBadRequest)
		return
	}
	if _, err := os.Stat(full); err == nil {
		http.Error(w, "File already exists", http.StatusConflict)
		return
	}
	if err := os.WriteFile(full, []byte(""), 0644); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
}

