package proxy

import (
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/shaiksadikjanu-cmd/cloud-os/internal/auth"
)

var validPort = regexp.MustCompile(`^[0-9]{1,5}$`)

func HandleProxy(w http.ResponseWriter, r *http.Request) {
	defer func() {
		if rec := recover(); rec != nil {
			http.Error(w, fmt.Sprintf("Proxy error: %v", rec), http.StatusInternalServerError)
		}
	}()

	// if token in URL, set cookie and redirect without token in URL
	if t := r.URL.Query().Get("token"); t != "" {
		if auth.ValidateToken(t) {
			http.SetCookie(w, &http.Cookie{
				Name:     "cloud_os_token",
				Value:    t,
				Path:     "/",
				MaxAge:   86400 * 365,
				HttpOnly: false,
				Secure:   true,
				SameSite: http.SameSiteLaxMode,
			})
			// redirect to same URL without token
			q := r.URL.Query()
			q.Del("token")
			r.URL.RawQuery = q.Encode()
			newURL := r.URL.String()
			http.Redirect(w, r, newURL, http.StatusFound)
			return
		}
	}

	if !auth.Validate(r) {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// extract port
	trimmed := strings.TrimPrefix(r.URL.Path, "/proxy/")
	parts   := strings.SplitN(trimmed, "/", 2)
	portStr := parts[0]

	if !validPort.MatchString(portStr) {
		http.Error(w, "Invalid port", http.StatusBadRequest)
		return
	}

	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1024 || port > 65535 {
		http.Error(w, "Port out of range", http.StatusBadRequest)
		return
	}

	subPath := "/"
	if len(parts) > 1 && parts[1] != "" {
		subPath = "/" + parts[1]
	}

	q := r.URL.Query()
	q.Del("token")

	targetURL, _ := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", port))
	proxy := httputil.NewSingleHostReverseProxy(targetURL)

	proxy.Director = func(req *http.Request) {
		req.URL.Scheme   = "http"
		req.URL.Host     = fmt.Sprintf("127.0.0.1:%d", port)
		req.URL.Path     = subPath
		req.URL.RawQuery = q.Encode()
		req.Host         = fmt.Sprintf("127.0.0.1:%d", port)
	}

	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusBadGateway)
		fmt.Fprintf(w, "Cannot reach app on port %s\nIs it running?\n\nError: %s", portStr, err)
	}

	proxy.ServeHTTP(w, r)
}
