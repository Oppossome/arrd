package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"

	"generic-arr-project/internal/library/apperr"
	"generic-arr-project/internal/store/db"
)

// AdminUsername is the account onboarding creates.
const AdminUsername = "admin"

// Role is what a user may do.
type Role string

const (
	RoleAdmin     Role = "admin"     // everything
	RoleRequester Role = "requester" // browse and ask for titles
)

// User is an account.
type User struct {
	ID       int64
	Username string
	Role     Role
	// AutoApprove lets a requester's requests skip approval.
	AutoApprove bool
	CreatedAt   string
}

// IsAdmin reports whether u may do everything.
func (u User) IsAdmin() bool { return u.Role == RoleAdmin }

// AutoApproves reports whether u's requests need no approval.
func (u User) AutoApproves() bool { return u.IsAdmin() || u.AutoApprove }

type userKey struct{}

// WithUser returns a context acting as u.
func WithUser(ctx context.Context, u User) context.Context {
	return context.WithValue(ctx, userKey{}, u)
}

// UserFrom returns the user the context acts as.
func UserFrom(ctx context.Context) (User, bool) {
	u, ok := ctx.Value(userKey{}).(User)
	return u, ok
}

func userFromRow(r db.User) User {
	return User{ID: r.ID, Username: r.Username, Role: Role(r.Role), AutoApprove: r.AutoApprove, CreatedAt: r.CreatedAt}
}

// No "@": Seerr apps sign in with an email address made from the name.
var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,32}$`)

// NewUser describes an account to create.
type NewUser struct {
	Username    string
	Password    string
	Role        Role
	AutoApprove bool
}

// CreateUser adds an account.
func (s *Service) CreateUser(ctx context.Context, in NewUser) (User, error) {
	if !usernamePattern.MatchString(in.Username) {
		return User{}, apperr.Invalid("username", "must be 1-32 letters, digits, dots, dashes or underscores")
	}
	if in.Role != RoleAdmin && in.Role != RoleRequester {
		return User{}, apperr.Invalid("role", "must be admin or requester")
	}
	if err := ValidatePassword("password", in.Password); err != nil {
		return User{}, err
	}
	hash, err := HashPassword(in.Password)
	if err != nil {
		return User{}, err
	}
	row, err := s.store.CreateUser(ctx, db.CreateUserParams{
		Username: in.Username, PasswordHash: hash, Role: string(in.Role), AutoApprove: in.AutoApprove,
	})
	if apperr.IsUniqueViolation(err) {
		return User{}, apperr.Conflict("there is already a user named %s", in.Username)
	}
	if err != nil {
		return User{}, fmt.Errorf("create user: %w", err)
	}
	return userFromRow(row), nil
}

// Users lists the accounts, oldest first.
func (s *Service) Users(ctx context.Context) ([]User, error) {
	rows, err := s.store.ListUsers(ctx)
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	out := make([]User, len(rows))
	for i, r := range rows {
		out[i] = userFromRow(r)
	}
	return out, nil
}

// User returns one account.
func (s *Service) User(ctx context.Context, id int64) (User, error) {
	row, err := s.store.GetUser(ctx, id)
	if err != nil {
		return User{}, apperr.NotFound(err, "user", id)
	}
	return userFromRow(row), nil
}

// FirstAdmin is the account the API key acts as.
func (s *Service) FirstAdmin(ctx context.Context) (User, error) {
	row, err := s.store.GetFirstAdmin(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, errors.New("there is no admin account")
	}
	if err != nil {
		return User{}, fmt.Errorf("load admin: %w", err)
	}
	return userFromRow(row), nil
}

// UserUpdate changes an account; nil fields are unchanged.
type UserUpdate struct {
	// Password resets the password, ending the user's sessions.
	Password    *string
	AutoApprove *bool
}

// UpdateUser applies in. keepSession is the caller's own session, which a
// password reset does not end.
func (s *Service) UpdateUser(ctx context.Context, id int64, in UserUpdate, keepSession string) (User, error) {
	if _, err := s.User(ctx, id); err != nil {
		return User{}, err
	}
	var hash string
	if in.Password != nil {
		if err := ValidatePassword("password", *in.Password); err != nil {
			return User{}, err
		}
		var err error
		if hash, err = HashPassword(*in.Password); err != nil {
			return User{}, err
		}
	}
	err := s.store.WithTx(ctx, func(q *db.Queries) error {
		if in.AutoApprove != nil {
			if err := q.SetUserAutoApprove(ctx, db.SetUserAutoApproveParams{ID: id, AutoApprove: *in.AutoApprove}); err != nil {
				return err
			}
		}
		if in.Password != nil {
			return setPassword(ctx, q, id, hash, keepSession)
		}
		return nil
	})
	if err != nil {
		return User{}, fmt.Errorf("update user: %w", err)
	}
	return s.User(ctx, id)
}

// DeleteUser removes an account with its sessions and requests. The last
// admin cannot be removed.
func (s *Service) DeleteUser(ctx context.Context, id int64) error {
	return s.store.WithTx(ctx, func(q *db.Queries) error {
		row, err := q.GetUser(ctx, id)
		if err != nil {
			return apperr.NotFound(err, "user", id)
		}
		if Role(row.Role) == RoleAdmin {
			admins, err := q.CountAdmins(ctx)
			if err != nil {
				return fmt.Errorf("count admins: %w", err)
			}
			if admins <= 1 {
				return apperr.Conflict("the last admin cannot be deleted")
			}
		}
		_, err = q.DeleteUser(ctx, id)
		return err
	})
}

// setPassword saves hash and ends the user's other sessions.
func setPassword(ctx context.Context, q *db.Queries, id int64, hash, keepSession string) error {
	if err := q.SetUserPasswordHash(ctx, db.SetUserPasswordHashParams{ID: id, PasswordHash: hash}); err != nil {
		return err
	}
	keep := ""
	if keepSession != "" {
		keep = hashToken(keepSession)
	}
	return q.DeleteOtherSessions(ctx, db.DeleteOtherSessionsParams{UserID: id, KeepIDHash: keep})
}
