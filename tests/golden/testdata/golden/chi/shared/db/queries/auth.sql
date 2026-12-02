-- name: AuthGetUserByID :one
SELECT * FROM users WHERE id = $1;
-- name: AuthGetUserByEmail :one
SELECT * FROM users WHERE email = $1;
-- name: AuthGetUserByUsername :one
SELECT * FROM users WHERE username = $1;
-- name: AuthGetUserByPhone :one
SELECT * FROM users WHERE phone = $1;
-- name: AuthGetUserByEmailOrUsername :one
SELECT * FROM users
WHERE LOWER(email) = LOWER($1) OR LOWER(username) = LOWER($1);
-- name: AuthCreateUser :one
INSERT INTO users (email, username, fullname, phone, avatar, password, auth_provider, verified, "role")
VALUES (sqlc.arg('email'), sqlc.arg('username'), sqlc.arg('fullname'), sqlc.arg('phone'), COALESCE(sqlc.narg('avatar')::TEXT, 'https://api.dicebear.com/7.x/avataaars/svg'), sqlc.arg('password'), 'local', false, 'user')
RETURNING *;
-- name: AuthCreateFacebookUser :one
INSERT INTO users (facebook_id, email, fullname, username, password, auth_provider, verified, "role")
VALUES (sqlc.arg('facebook_id'), sqlc.arg('email'), sqlc.arg('fullname'), split_part(sqlc.arg('email'), '@', 1) || '_' || substr(md5(random()::text), 1, 6), '', 'facebook', true, 'user')
RETURNING *;
-- name: AuthCreateGoogleUser :one
INSERT INTO users (google_id, email, fullname, avatar, username, password, auth_provider, verified, "role")
VALUES (sqlc.arg('google_id'), sqlc.arg('email'), sqlc.arg('fullname'), sqlc.arg('avatar'), split_part(sqlc.arg('email'), '@', 1) || '_' || substr(md5(random()::text), 1, 6), '', 'google', true, 'user')
RETURNING *;
-- name: AuthGetUserByFacebookID :one
SELECT * FROM users WHERE facebook_id = $1;
-- name: AuthGetUserByGoogleID :one
SELECT * FROM users WHERE google_id = $1;
-- name: AuthGetUserByEmailOrUsernameForgot :one
SELECT * FROM users
WHERE LOWER(email) = LOWER($1) OR LOWER(username) = LOWER($1);
-- name: AuthSetVerified :exec
UPDATE users SET verified = sqlc.arg('verified') WHERE LOWER(email) = LOWER(sqlc.arg('email'));
-- name: AuthSetPassword :exec
UPDATE users SET password = sqlc.arg('password') WHERE id = sqlc.arg('id');
