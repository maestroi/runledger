package auth

import (
	"net/http"
	"strings"
	"time"
)

const CookieName = "runledger_token"

func Middleware(token string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if token == "" {
			http.Error(w, "auth not configured", http.StatusInternalServerError)
			return
		}
		got := TokenFromRequest(r)
		if got == "" {
			if _, p, ok := r.BasicAuth(); ok && p == token {
				got = p
			}
		}
		if got != token {
			if wantsHTML(r) {
				http.Redirect(w, r, "/login?next="+r.URL.RequestURI(), http.StatusFound)
				return
			}
			w.Header().Set("WWW-Authenticate", `Bearer realm="runledger"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		// Persist query-token into a cookie for normal browser navigation.
		if q := r.URL.Query().Get("token"); q == token {
			SetTokenCookie(w, r, token)
		}
		next.ServeHTTP(w, r)
	})
}

func TokenFromRequest(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if h == "" {
		if t := r.URL.Query().Get("token"); t != "" {
			return t
		}
		if c, err := r.Cookie(CookieName); err == nil {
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

func SetTokenCookie(w http.ResponseWriter, r *http.Request, token string) {
	secure := r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   secure,
		Expires:  time.Now().UTC().Add(30 * 24 * time.Hour),
	})
}

func ClearTokenCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		MaxAge:   -1,
	})
}

func wantsHTML(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept"), "text/html")
}
