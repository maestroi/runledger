package auth

import (
	"net/http"
	"strings"
)

func Middleware(token string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if token == "" {
			http.Error(w, "auth not configured", http.StatusInternalServerError)
			return
		}
		got := bearer(r)
		if got == "" {
			if u, p, ok := r.BasicAuth(); ok && u != "" && p == token {
				got = p
			}
		}
		if got != token {
			w.Header().Set("WWW-Authenticate", `Bearer realm="runledger"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func bearer(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if h == "" {
		if t := r.URL.Query().Get("token"); t != "" {
			return t
		}
		if c, err := r.Cookie("runledger_token"); err == nil {
			return c.Value
		}
		return ""
	}
	const prefix = "Bearer "
	if strings.HasPrefix(h, prefix) {
		return strings.TrimSpace(h[len(prefix):])
	}
	return ""
}
