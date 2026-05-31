package auth

import (
	"crypto/subtle"
	"net/http"
	"os"
)

var token = os.Getenv("CLOUD_OS_TOKEN")

func ValidateToken(t string) bool {
	if token == "" || t == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(t), []byte(token)) == 1
}

func Validate(r *http.Request) bool {
	if token == "" {
		return false
	}
	// check query param
	if t := r.URL.Query().Get("token"); t != "" {
		return ValidateToken(t)
	}
	// check cookie
	if c, err := r.Cookie("cloud_os_token"); err == nil {
		return ValidateToken(c.Value)
	}
	// check header
	if t := r.Header.Get("X-Cloud-OS-Token"); t != "" {
		return ValidateToken(t)
	}
	return false
}
