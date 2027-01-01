package httpapi

import (
	"context"
	"net/http"

	"generic-arr-project/internal/httpapi/apigen"
	"generic-arr-project/internal/httpreq"
	"generic-arr-project/internal/library/auth"
)

const sessionCookieName = "arrd_session"

func sessionCookie(r *http.Request) string { return httpreq.Cookie(r, sessionCookieName) }

// sessionCookieFor returns the cookie that signs the client in with token.
func sessionCookieFor(r *http.Request, token string) *http.Cookie {
	return httpreq.SessionCookie(r, sessionCookieName, token, auth.SessionTTL)
}

// Session reports what the UI should show: setup, login or the app.
func (h *handlers) Session(ctx context.Context, _ apigen.SessionRequestObject) (apigen.SessionResponseObject, error) {
	out := apigen.Session200JSONResponse{SetupComplete: h.svc.Auth.SetupComplete()}
	if out.SetupComplete {
		user, err := h.svc.Auth.ValidateSession(ctx, sessionCookie(httpRequest(ctx)))
		if err != nil {
			return nil, err
		}
		if user != nil {
			u := toAPIUser(*user)
			out.Authenticated, out.User = true, &u
		}
	}
	return out, nil
}

func (h *handlers) Login(ctx context.Context, req apigen.LoginRequestObject) (apigen.LoginResponseObject, error) {
	if !h.svc.Auth.SetupComplete() {
		return nil, errSetupRequired
	}
	r := httpRequest(ctx)
	token, _, err := h.svc.Auth.Login(ctx, req.Body.Username, req.Body.Password, httpreq.ClientIP(r))
	if err != nil {
		return nil, err
	}
	cookie := sessionCookieFor(r, token).String()
	return apigen.Login204Response{Headers: apigen.Login204ResponseHeaders{SetCookie: &cookie}}, nil
}

func (h *handlers) Logout(ctx context.Context, _ apigen.LogoutRequestObject) (apigen.LogoutResponseObject, error) {
	r := httpRequest(ctx)
	if err := h.svc.Auth.Logout(ctx, sessionCookie(r)); err != nil {
		return nil, err
	}
	cookie := httpreq.ExpiredCookie(r, sessionCookieName).String()
	return apigen.Logout204Response{Headers: apigen.Logout204ResponseHeaders{SetCookie: &cookie}}, nil
}

// ChangePassword keeps the caller's own session and ends all others.
func (h *handlers) ChangePassword(ctx context.Context, req apigen.ChangePasswordRequestObject) (apigen.ChangePasswordResponseObject, error) {
	err := h.svc.Auth.ChangePassword(ctx, currentUser(ctx).ID, req.Body.CurrentPassword, req.Body.NewPassword, sessionCookie(httpRequest(ctx)))
	if err != nil {
		return nil, err
	}
	return apigen.ChangePassword204Response{}, nil
}
