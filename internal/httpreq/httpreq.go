// Package httpreq holds what the packages that serve arrd's APIs share: facts
// about the client of a request, and session cookies.
package httpreq

import (
	"net"
	"net/http"
	"strings"
	"time"
)

// Secure reports whether the client reached us over HTTPS, directly or
// through a TLS-terminating reverse proxy.
func Secure(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

// ClientIP is the address used for login rate limiting. Forwarding headers
// are ignored on purpose: they are trivially spoofed.
func ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// Cookie is the value of the named cookie, or "" if r has none.
func Cookie(r *http.Request, name string) string {
	c, err := r.Cookie(name)
	if err != nil {
		return ""
	}
	return c.Value
}

// SessionCookie returns the cookie that signs the client in with token.
func SessionCookie(r *http.Request, name, token string, ttl time.Duration) *http.Cookie {
	return &http.Cookie{
		Name: name, Value: token, Path: "/", MaxAge: int(ttl.Seconds()), HttpOnly: true,
		SameSite: http.SameSiteStrictMode, Secure: Secure(r),
	}
}

// ExpiredCookie returns the cookie that signs the client out.
func ExpiredCookie(r *http.Request, name string) *http.Cookie {
	c := SessionCookie(r, name, "", 0)
	c.MaxAge = -1
	return c
}
