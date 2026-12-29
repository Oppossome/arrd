package seerr

import (
	"errors"
	"net/http"

	"generic-arr-project/internal/httpreq"
	"generic-arr-project/internal/library/apperr"
	"generic-arr-project/internal/library/auth"
)

// sessionCookieName is Seerr's. The web UI's own cookie is not accepted here,
// so a signed-in browser does not lend its session to this API.
const sessionCookieName = "connect.sid"

const forbiddenMessage = "You do not have permission to access this endpoint"

func (h *handlers) requireSetup(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !h.svc.Auth.SetupComplete() {
			writeJSON(w, http.StatusServiceUnavailable, errorBody{Message: "arrd is not set up yet"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// requireUser accepts the API key or a session from signing in here. Seerr
// answers 403, not 401, to callers it does not know.
func (h *handlers) requireUser(next http.Handler) http.Handler {
	// Browsers never attach the API key on their own, but they do cookies.
	protection := http.NewCrossOriginProtection()
	protection.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { writeForbidden(w) }))
	sameOrigin := protection.Handler(next)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if key := r.Header.Get("X-Api-Key"); key != "" {
			// X-Api-User acts for another user; there is only the one.
			actAs := r.Header.Get("X-Api-User")
			if !h.svc.Auth.CheckAPIKey(key) || (actAs != "" && actAs != adminIDText) {
				writeForbidden(w)
				return
			}
			next.ServeHTTP(w, r)
			return
		}
		valid, err := h.svc.Auth.ValidateSession(r.Context(), httpreq.Cookie(r, sessionCookieName))
		if err != nil {
			h.writeErr(w, r, err)
			return
		}
		if !valid {
			writeForbidden(w)
			return
		}
		sameOrigin.ServeHTTP(w, r)
	})
}

func writeForbidden(w http.ResponseWriter) {
	writeJSON(w, http.StatusForbidden, errorBody{
		Status: http.StatusForbidden, Message: forbiddenMessage, Error: forbiddenMessage,
	})
}

// login signs in with arrd's admin password. arrd has no user names, so
// whichever name or email comes with it is ignored.
func (h *handlers) login(w http.ResponseWriter, r *http.Request) {
	h.serve(func(r *http.Request) (response, error) {
		var body struct {
			Password string `json:"password"`
		}
		if err := decodeBody(r, &body); err != nil {
			return response{}, err
		}
		token, err := h.svc.Auth.Login(r.Context(), body.Password, httpreq.ClientIP(r))
		if errors.Is(err, apperr.ErrInvalidCredentials) {
			return response{}, fail(http.StatusForbidden, "Access denied.")
		}
		if err != nil {
			return response{}, err
		}
		u, err := h.admin(r.Context())
		if err != nil {
			return response{}, err
		}
		http.SetCookie(w, httpreq.SessionCookie(r, sessionCookieName, token, auth.SessionTTL))
		return ok(u)
	})(w, r)
}

func (h *handlers) logout(w http.ResponseWriter, r *http.Request) {
	h.serve(func(r *http.Request) (response, error) {
		if err := h.svc.Auth.Logout(r.Context(), httpreq.Cookie(r, sessionCookieName)); err != nil {
			return response{}, err
		}
		http.SetCookie(w, httpreq.ExpiredCookie(r, sessionCookieName))
		return ok(map[string]string{"status": "ok"})
	})(w, r)
}
