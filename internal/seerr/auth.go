package seerr

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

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
			if !h.svc.Auth.CheckAPIKey(key) {
				writeForbidden(w)
				return
			}
			user, err := h.apiUser(r)
			if errors.Is(err, apperr.ErrNotFound) {
				writeForbidden(w)
				return
			}
			if err != nil {
				h.writeErr(w, r, err)
				return
			}
			next.ServeHTTP(w, r.WithContext(auth.WithUser(r.Context(), user)))
			return
		}
		user, err := h.svc.Auth.ValidateSession(r.Context(), httpreq.Cookie(r, sessionCookieName))
		if err != nil {
			h.writeErr(w, r, err)
			return
		}
		if user == nil {
			writeForbidden(w)
			return
		}
		sameOrigin.ServeHTTP(w, r.WithContext(auth.WithUser(r.Context(), *user)))
	})
}

// apiUser is who a caller with the API key acts as: the first admin, or the
// user named by X-Api-User.
func (h *handlers) apiUser(r *http.Request) (auth.User, error) {
	actAs := r.Header.Get("X-Api-User")
	if actAs == "" {
		return h.svc.Auth.FirstAdmin(r.Context())
	}
	id, err := strconv.ParseInt(actAs, 10, 64)
	if err != nil {
		return auth.User{}, apperr.ErrNotFound
	}
	return h.svc.Auth.User(r.Context(), id)
}

// currentUser is who requireUser let through.
func currentUser(ctx context.Context) auth.User {
	user, _ := auth.UserFrom(ctx)
	return user
}

// adminOnly refuses requesters.
func (h *handlers) adminOnly(e endpoint) http.HandlerFunc {
	return h.serve(func(r *http.Request) (response, error) {
		if !currentUser(r.Context()).IsAdmin() {
			return response{}, fail(http.StatusForbidden, forbiddenMessage)
		}
		return e(r)
	})
}

func writeForbidden(w http.ResponseWriter) {
	writeJSON(w, http.StatusForbidden, errorBody{
		Status: http.StatusForbidden, Message: forbiddenMessage, Error: forbiddenMessage,
	})
}

// emailDomain turns a user name into the email address Seerr users have.
const emailDomain = "@arrd.local"

// login signs in with a user name, given as such or as an email address, and
// password.
func (h *handlers) login(w http.ResponseWriter, r *http.Request) {
	h.serve(func(r *http.Request) (response, error) {
		var body struct {
			Email    string `json:"email"`
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := decodeBody(r, &body); err != nil {
			return response{}, err
		}
		name := strings.TrimSuffix(cmp.Or(body.Username, body.Email), emailDomain)
		token, signed, err := h.svc.Auth.Login(r.Context(), name, body.Password, httpreq.ClientIP(r))
		if errors.Is(err, apperr.ErrInvalidCredentials) {
			return response{}, fail(http.StatusForbidden, "Access denied.")
		}
		if err != nil {
			return response{}, err
		}
		u, err := h.userWithCount(r.Context(), signed)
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
