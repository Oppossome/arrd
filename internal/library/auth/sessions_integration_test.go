package auth_test

import (
	"context"
	"errors"
	"generic-arr-project/internal/library/apperr"
	"generic-arr-project/internal/library/auth"
	"generic-arr-project/internal/library/libtest"
	"testing"
	"time"
)

func TestLoginSessionsAndRateLimit(t *testing.T) {
	ctx := context.Background()
	base := t.TempDir()
	env := libtest.NewEnv(t, base, "http://unused", libtest.BasicSetup(base), nil)
	svc := env.Svc
	now := time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)
	env.SetNow(func() time.Time { return now })

	token, _, err := svc.Auth.Login(ctx, "admin", libtest.TestPassword, "10.0.0.1")
	if err != nil || token == "" {
		t.Fatalf("login = %q, %v", token, err)
	}
	if u, _ := svc.Auth.ValidateSession(ctx, token); u == nil {
		t.Fatal("fresh session invalid")
	}
	if u, _ := svc.Auth.ValidateSession(ctx, token+"x"); u != nil {
		t.Error("forged session accepted")
	}

	// Sliding expiry: used on day 29, the session survives past day 31.
	now = now.Add(29 * 24 * time.Hour)
	if u, _ := svc.Auth.ValidateSession(ctx, token); u == nil {
		t.Fatal("session expired early")
	}
	now = now.Add(2 * 24 * time.Hour)
	if u, _ := svc.Auth.ValidateSession(ctx, token); u == nil {
		t.Fatal("sliding renewal did not extend the session")
	}
	// Unused for 31 days, it expires and is purged.
	now = now.Add(31 * 24 * time.Hour)
	if u, _ := svc.Auth.ValidateSession(ctx, token); u != nil {
		t.Error("expired session accepted")
	}
	if err := svc.Auth.PurgeExpiredSessions(ctx); err != nil {
		t.Fatal(err)
	}

	// Five failures from one address lock it out; others are unaffected.
	for i := 0; i < auth.LoginMaxFailures; i++ {
		if _, _, err := svc.Auth.Login(ctx, "admin", "wrong", "10.0.0.2"); !errors.Is(err, apperr.ErrInvalidCredentials) {
			t.Fatalf("attempt %d: %v", i, err)
		}
	}
	var rl *apperr.RateLimitedError
	if _, _, err := svc.Auth.Login(ctx, "admin", libtest.TestPassword, "10.0.0.2"); !errors.As(err, &rl) || rl.RetryAfter <= 0 {
		t.Fatalf("6th attempt = %v, want rate limit", err)
	}
	if _, _, err := svc.Auth.Login(ctx, "admin", libtest.TestPassword, "10.0.0.3"); err != nil {
		t.Errorf("other client blocked: %v", err)
	}
	now = now.Add(auth.LoginWindow)
	if _, _, err := svc.Auth.Login(ctx, "admin", libtest.TestPassword, "10.0.0.2"); err != nil {
		t.Errorf("still blocked after the window: %v", err)
	}

	// Changing the password keeps the caller's session and ends the others.
	a, _, _ := svc.Auth.Login(ctx, "admin", libtest.TestPassword, "10.0.0.4")
	b, _, _ := svc.Auth.Login(ctx, "admin", libtest.TestPassword, "10.0.0.4")
	if err := svc.Auth.ChangePassword(ctx, 1, "wrong", "another long one", a); err == nil {
		t.Error("password changed without the current password")
	}
	if err := svc.Auth.ChangePassword(ctx, 1, libtest.TestPassword, "short", a); err == nil {
		t.Error("short password accepted")
	}
	if err := svc.Auth.ChangePassword(ctx, 1, libtest.TestPassword, "another long one", a); err != nil {
		t.Fatal(err)
	}
	if u, _ := svc.Auth.ValidateSession(ctx, a); u == nil {
		t.Error("caller's session ended by password change")
	}
	if u, _ := svc.Auth.ValidateSession(ctx, b); u != nil {
		t.Error("other session survived password change")
	}
	if _, _, err := svc.Auth.Login(ctx, "admin", libtest.TestPassword, "10.0.0.5"); !errors.Is(err, apperr.ErrInvalidCredentials) {
		t.Error("old password still works")
	}
	if err := svc.Auth.Logout(ctx, a); err != nil {
		t.Fatal(err)
	}
	if u, _ := svc.Auth.ValidateSession(ctx, a); u != nil {
		t.Error("session valid after logout")
	}
}

func TestLoginClearsOnlyThatUsersFailures(t *testing.T) {
	ctx := context.Background()
	base := t.TempDir()
	svc := libtest.NewEnv(t, base, "http://unused", libtest.BasicSetup(base), nil).Svc
	if _, err := svc.Auth.CreateUser(ctx, auth.NewUser{Username: "ana", Password: libtest.TestPassword, Role: auth.RoleRequester}); err != nil {
		t.Fatal(err)
	}
	const client = "10.0.0.3"
	guess := func(username string) {
		t.Helper()
		if _, _, err := svc.Auth.Login(ctx, username, "wrong-password", client); !errors.Is(err, apperr.ErrInvalidCredentials) {
			t.Fatalf("guess at %s: %v", username, err)
		}
	}
	signIn := func(username string) error {
		_, _, err := svc.Auth.Login(ctx, username, libtest.TestPassword, client)
		return err
	}

	// Signing in clears one's own mistakes, however the name is capitalised.
	for range auth.LoginMaxFailures - 1 {
		guess("ANA")
	}
	if err := signIn("ana"); err != nil {
		t.Fatal(err)
	}
	// It does not clear guesses at another account.
	for range auth.LoginMaxFailures - 1 {
		guess("admin")
	}
	if err := signIn("ana"); err != nil {
		t.Fatal(err)
	}
	guess("admin")
	var rl *apperr.RateLimitedError
	if err := signIn("admin"); !errors.As(err, &rl) {
		t.Fatalf("after %d guesses at admin: %v, want rate limit", auth.LoginMaxFailures, err)
	}
}
