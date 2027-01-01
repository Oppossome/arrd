package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/argon2"

	"generic-arr-project/internal/library/apperr"
	"generic-arr-project/internal/store/db"
)

const (
	minPasswordLength = 8
	// SessionTTL is how long a session lasts without being used.
	SessionTTL = 30 * 24 * time.Hour
	// sessionTouchEvery limits session writes: a request extends the session
	// at most this often.
	sessionTouchEvery = time.Minute

	// LoginMaxFailures failed logins within LoginWindow lock a client out.
	LoginMaxFailures = 5
	LoginWindow      = 15 * time.Minute

	// TimeLayout is how times are stored.
	TimeLayout = "2006-01-02T15:04:05Z"
)

// argon2id parameters (OWASP's minimum recommendation is m=19MiB, t=2).
const (
	argonTime    = 2
	argonMemory  = 64 * 1024 // KiB
	argonThreads = 2
	argonKeyLen  = 32
	argonSaltLen = 16
)

func ValidatePassword(field, pw string) error {
	if len([]rune(pw)) < minPasswordLength {
		return apperr.Invalid(field, "must be at least %d characters", minPasswordLength)
	}
	if len(pw) > 1024 {
		return apperr.Invalid(field, "is too long")
	}
	return nil
}

// HashPassword returns an argon2id PHC string.
func HashPassword(pw string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate salt: %w", err)
	}
	key := argon2.IDKey([]byte(pw), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemory, argonTime, argonThreads, b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// checkPassword verifies pw against a PHC string from HashPassword.
func checkPassword(pw, phc string) (bool, error) {
	parts := strings.Split(phc, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, errors.New("unsupported password hash format")
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, errors.New("unsupported argon2 version")
	}
	var mem uint32
	var t uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &mem, &t, &threads); err != nil {
		return false, fmt.Errorf("parse argon2 parameters: %w", err)
	}
	b64 := base64.RawStdEncoding
	salt, err := b64.DecodeString(parts[4])
	if err != nil {
		return false, fmt.Errorf("decode salt: %w", err)
	}
	want, err := b64.DecodeString(parts[5])
	if err != nil {
		return false, fmt.Errorf("decode hash: %w", err)
	}
	got := argon2.IDKey([]byte(pw), salt, t, mem, threads, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

func newSessionToken() (token, idHash string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", fmt.Errorf("generate session token: %w", err)
	}
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, hashToken(token), nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// loginLimiter counts failed logins per client key (IP address), remembering
// which user each was for: signing in forgives only one's own, so a user
// cannot reset the count while guessing someone else's password.
type loginLimiter struct {
	mu       sync.Mutex
	failures map[string][]loginFailure
}

type loginFailure struct {
	at       time.Time
	username string // lowercase: usernames ignore case
}

func (l *loginLimiter) check(key string, now time.Time) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	recent := l.prune(key, now)
	if len(recent) >= LoginMaxFailures {
		return &apperr.RateLimitedError{RetryAfter: recent[0].at.Add(LoginWindow).Sub(now)}
	}
	return nil
}

func (l *loginLimiter) fail(key, username string, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.failures == nil {
		l.failures = map[string][]loginFailure{}
	}
	l.failures[key] = append(l.prune(key, now), loginFailure{at: now, username: strings.ToLower(username)})
}

func (l *loginLimiter) forgive(key, username string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	username = strings.ToLower(username)
	l.keep(key, func(f loginFailure) bool { return f.username != username })
}

// prune drops failures outside the window; the caller holds the lock.
func (l *loginLimiter) prune(key string, now time.Time) []loginFailure {
	return l.keep(key, func(f loginFailure) bool { return now.Sub(f.at) < LoginWindow })
}

// keep drops the failures that wanted rejects; the caller holds the lock.
func (l *loginLimiter) keep(key string, wanted func(loginFailure) bool) []loginFailure {
	var kept []loginFailure
	for _, f := range l.failures[key] {
		if wanted(f) {
			kept = append(kept, f)
		}
	}
	if len(kept) == 0 {
		delete(l.failures, key)
	} else {
		l.failures[key] = kept
	}
	return kept
}

// Login checks a user's password and returns a new session token.
// clientKey (normally the client IP) is used for rate limiting.
func (s *Service) Login(ctx context.Context, username, password, clientKey string) (string, User, error) {
	now := s.now()
	if err := s.logins.check(clientKey, now); err != nil {
		return "", User{}, err
	}
	user, err := s.store.GetUserByUsername(ctx, username)
	unknown := errors.Is(err, sql.ErrNoRows)
	if err != nil && !unknown {
		return "", User{}, fmt.Errorf("load user: %w", err)
	}
	if unknown {
		// Take as long as for a wrong password, so names can't be guessed.
		user.PasswordHash = unknownUserHash()
	}
	ok, err := checkPassword(password, user.PasswordHash)
	if err != nil {
		return "", User{}, err
	}
	if !ok || unknown {
		s.logins.fail(clientKey, username, now)
		s.log.Warn().Str("client", clientKey).Msg("failed login")
		return "", User{}, apperr.ErrInvalidCredentials
	}
	s.logins.forgive(clientKey, username)
	token, err := s.CreateSession(ctx, s.store.Queries, user.ID)
	if err != nil {
		return "", User{}, err
	}
	return token, userFromRow(user), nil
}

var unknownUserHash = sync.OnceValue(func() string {
	// Hashing only fails without randomness, and then sessions fail too.
	hash, _ := HashPassword("no such user")
	return hash
})

// CreateSession starts a session for a user in q (e.g. a setup transaction)
// and returns its token.
func (s *Service) CreateSession(ctx context.Context, q *db.Queries, userID int64) (string, error) {
	token, idHash, err := newSessionToken()
	if err != nil {
		return "", err
	}
	now := s.now().UTC()
	if err := q.CreateSession(ctx, db.CreateSessionParams{
		IDHash: idHash, UserID: userID, Now: now.Format(TimeLayout), ExpiresAt: now.Add(SessionTTL).Format(TimeLayout),
	}); err != nil {
		return "", fmt.Errorf("create session: %w", err)
	}
	return token, nil
}

// ValidateSession returns the user token is signed in as, nil if it is not a
// live session. It extends the session (sliding expiry) at most once a minute.
func (s *Service) ValidateSession(ctx context.Context, token string) (*User, error) {
	if token == "" {
		return nil, nil
	}
	now := s.now().UTC()
	idHash := hashToken(token)
	sess, err := s.store.GetValidSession(ctx, db.GetValidSessionParams{IDHash: idHash, Now: now.Format(TimeLayout)})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load session: %w", err)
	}
	if last, err := time.Parse(TimeLayout, sess.LastSeenAt); err != nil || now.Sub(last) >= sessionTouchEvery {
		if err := s.store.TouchSession(ctx, db.TouchSessionParams{
			IDHash: idHash, Now: now.Format(TimeLayout), ExpiresAt: now.Add(SessionTTL).Format(TimeLayout),
		}); err != nil {
			s.log.Warn().Err(err).Msg("extend session")
		}
	}
	user := userFromRow(sess.User)
	return &user, nil
}

// Logout ends a session.
func (s *Service) Logout(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	return s.store.DeleteSession(ctx, hashToken(token))
}

// ChangePassword replaces a user's own password after checking the current
// one, and ends their other sessions.
func (s *Service) ChangePassword(ctx context.Context, userID int64, current, next, keepSession string) error {
	user, err := s.store.GetUser(ctx, userID)
	if err != nil {
		return apperr.NotFound(err, "user", userID)
	}
	ok, err := checkPassword(current, user.PasswordHash)
	if err != nil {
		return err
	}
	if !ok {
		return apperr.Invalid("current_password", "is wrong")
	}
	if err := ValidatePassword("new_password", next); err != nil {
		return err
	}
	hash, err := HashPassword(next)
	if err != nil {
		return err
	}
	return s.store.WithTx(ctx, func(q *db.Queries) error {
		return setPassword(ctx, q, userID, hash, keepSession)
	})
}

// PurgeExpiredSessions deletes expired sessions.
func (s *Service) PurgeExpiredSessions(ctx context.Context) error {
	_, err := s.store.DeleteExpiredSessions(ctx, s.now().UTC().Format(TimeLayout))
	return err
}
