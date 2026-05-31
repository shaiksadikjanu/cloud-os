package main

import (
	"log"
	"net/http"
	"os"

	"github.com/shaiksadikjanu-cmd/cloud-os/internal/apps"
	"github.com/shaiksadikjanu-cmd/cloud-os/internal/fs"
	"github.com/shaiksadikjanu-cmd/cloud-os/internal/proxy"
	"github.com/shaiksadikjanu-cmd/cloud-os/internal/system"
	"github.com/shaiksadikjanu-cmd/cloud-os/internal/terminal"
)

func serveHTML(file string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "./web/static/"+file)
	}
}

func main() {
	// page routes
	http.HandleFunc("/", serveHTML("index.html"))
	http.HandleFunc("/home", serveHTML("home.html"))
	http.HandleFunc("/terminal", serveHTML("terminal.html"))
	http.HandleFunc("/files", serveHTML("files.html"))
	http.HandleFunc("/editor", serveHTML("editor.html"))
	http.HandleFunc("/monitor", serveHTML("monitor.html"))
	http.HandleFunc("/apps", serveHTML("apps.html"))

	// terminal
	http.HandleFunc("/ws/terminal", terminal.HandleTerminal)

	// system
	http.HandleFunc("/api/stats",     system.HandleStats)
	http.HandleFunc("/api/processes", system.HandleProcesses)
	http.HandleFunc("/api/kill",      system.HandleKill)

	// file manager
	http.HandleFunc("/api/files/list",   fs.HandleList)
	http.HandleFunc("/api/files/read",   fs.HandleRead)
	http.HandleFunc("/api/files/write",  fs.HandleWrite)
	http.HandleFunc("/api/files/delete", fs.HandleDelete)
	http.HandleFunc("/api/files/mkdir",  fs.HandleMkdir)
	http.HandleFunc("/api/files/rename", fs.HandleRename)
	http.HandleFunc("/api/files/upload", fs.HandleUpload)
	http.HandleFunc("/api/files/create", fs.HandleCreate)

	// apps manager
	http.HandleFunc("/api/apps/list",     apps.HandleList)
	http.HandleFunc("/api/apps/register", apps.HandleRegister)
	http.HandleFunc("/api/apps/start",    apps.HandleStart)
	http.HandleFunc("/api/apps/stop",     apps.HandleStop)
	http.HandleFunc("/api/apps/delete",   apps.HandleDelete)
	http.HandleFunc("/ws/logs",           apps.HandleLogs)

	// proxy
	http.HandleFunc("/proxy/", proxy.HandleProxy)

	// static assets
	http.Handle("/static/", http.StripPrefix("/static/",
		http.FileServer(http.Dir("./web/static"))))

	certFile := "/etc/letsencrypt/live/cloud-work.online/fullchain.pem"
	keyFile  := "/etc/letsencrypt/live/cloud-work.online/privkey.pem"

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	// if certs exist serve HTTPS
	if _, err := os.Stat(certFile); err == nil {
		log.Println("Cloud-OS starting with HTTPS on :443")
		// redirect HTTP to HTTPS
		go func() {
			http.ListenAndServe(":80", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, "https://cloud-work.online"+r.RequestURI, http.StatusMovedPermanently)
			}))
		}()
		log.Fatal(http.ListenAndServeTLS(":443", certFile, keyFile, nil))
	} else {
		log.Println("Cloud-OS starting on :"+port)
		log.Fatal(http.ListenAndServe(":"+port, nil))
	}
}
