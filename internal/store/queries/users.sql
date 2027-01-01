-- name: CreateUser :one
INSERT INTO users (username, password_hash, role, auto_approve)
VALUES (@username, @password_hash, @role, @auto_approve)
RETURNING *;

-- name: GetUser :one
SELECT * FROM users WHERE id = @id;

-- name: GetUserByUsername :one
SELECT * FROM users WHERE username = @username;

-- name: GetFirstAdmin :one
SELECT * FROM users WHERE role = 'admin' ORDER BY id LIMIT 1;

-- name: ListUsers :many
SELECT * FROM users ORDER BY id;

-- name: CountAdmins :one
SELECT COUNT(*) FROM users WHERE role = 'admin';

-- name: SetUserPasswordHash :exec
UPDATE users SET password_hash = @password_hash WHERE id = @id;

-- name: SetUserAutoApprove :exec
UPDATE users SET auto_approve = @auto_approve WHERE id = @id;

-- name: DeleteUser :execrows
DELETE FROM users WHERE id = @id;
