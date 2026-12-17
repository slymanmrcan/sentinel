package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

func (s *Store) UserCount(ctx context.Context) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&count)
	return count, err
}

func (s *Store) CreateUser(ctx context.Context, user User) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO users (id, email, password_hash, name, role, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		user.ID, user.Login, user.PasswordHash, user.Name, user.Role, user.CreatedAt,
	)
	return err
}

func (s *Store) UserByLogin(ctx context.Context, login string) (User, error) {
	var user User
	err := s.db.QueryRowContext(ctx,
		`SELECT id, email, password_hash, name, role, created_at FROM users WHERE lower(email) = lower(?)`,
		login,
	).Scan(&user.ID, &user.Login, &user.PasswordHash, &user.Name, &user.Role, &user.CreatedAt)
	return user, err
}

func (s *Store) UserByID(ctx context.Context, id string) (User, error) {
	var user User
	err := s.db.QueryRowContext(ctx,
		`SELECT id, email, password_hash, name, role, created_at FROM users WHERE id = ?`,
		id,
	).Scan(&user.ID, &user.Login, &user.PasswordHash, &user.Name, &user.Role, &user.CreatedAt)
	return user, err
}

func (s *Store) FirstAdmin(ctx context.Context) (User, error) {
	var user User
	err := s.db.QueryRowContext(ctx, `
		SELECT id, email, password_hash, name, role, created_at
		FROM users
		WHERE role = 'admin'
		ORDER BY created_at
		LIMIT 1
	`).Scan(&user.ID, &user.Login, &user.PasswordHash, &user.Name, &user.Role, &user.CreatedAt)
	return user, err
}

// UpdateCredentials revokes sessions atomically when the password changes.
// Match the verified hash so a concurrent password change cannot be overwritten.
func (s *Store) UpdateCredentials(ctx context.Context, user User, previousHash string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	result, err := tx.ExecContext(ctx, `
		UPDATE users
		SET email = ?, name = ?, password_hash = ?
		WHERE id = ? AND password_hash = ?
	`, user.Login, user.Name, user.PasswordHash, user.ID, previousHash)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return sql.ErrNoRows
	}
	if user.PasswordHash != previousHash {
		if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, user.ID); err != nil {
			return fmt.Errorf("revoke user sessions: %w", err)
		}
	}
	return tx.Commit()
}

func (s *Store) CreateSession(ctx context.Context, session Session) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sessions (token_hash, user_id, csrf_token, expires_at, created_at) VALUES (?, ?, ?, ?, ?)`,
		session.TokenHash, session.User.ID, session.CSRFToken, session.ExpiresAt, time.Now(),
	)
	return err
}

func (s *Store) SessionByTokenHash(ctx context.Context, tokenHash string) (Session, error) {
	if _, pending := s.pendingLogouts.Load(tokenHash); pending {
		return Session{}, sql.ErrNoRows
	}
	var session Session
	err := s.db.QueryRowContext(ctx, `
		SELECT s.token_hash, s.csrf_token, s.expires_at,
		       u.id, u.email, u.password_hash, u.name, u.role, u.created_at
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ? AND s.expires_at > now()
	`, tokenHash).Scan(
		&session.TokenHash, &session.CSRFToken, &session.ExpiresAt,
		&session.User.ID, &session.User.Login, &session.User.PasswordHash,
		&session.User.Name, &session.User.Role, &session.User.CreatedAt,
	)
	return session, err
}

func (s *Store) DeleteSession(ctx context.Context, tokenHash string) error {
	// Deny further requests even if the database is busy or read-only.
	s.pendingLogouts.Store(tokenHash, struct{}{})
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, tokenHash)
	if err == nil {
		s.pendingLogouts.Delete(tokenHash)
	}
	return err
}

func (s *Store) retryPendingLogouts(ctx context.Context) error {
	var err error
	s.pendingLogouts.Range(func(key, _ any) bool {
		err = s.DeleteSession(ctx, key.(string))
		return err == nil
	})
	return err
}

func (s *Store) DeleteExpiredSessions(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= now()`)
	return err
}

func (s *Store) LockoutRemaining(ctx context.Context, identifier string) (time.Duration, error) {
	var lockedUntil time.Time
	err := s.db.QueryRowContext(ctx,
		`SELECT locked_until FROM login_attempts WHERE identifier = ?`,
		identifier,
	).Scan(&lockedUntil)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	remaining := time.Until(lockedUntil)
	if remaining < 0 {
		return 0, nil
	}
	return remaining, nil
}

func (s *Store) RegisterLoginFailure(ctx context.Context, identifier string, maxFailures int, lockout time.Duration) error {
	now := time.Now()
	initialLock := time.Time{}
	if maxFailures <= 1 {
		initialLock = now.Add(lockout)
	}
	// One statement avoids a delete/insert gap and lost increments. Expired
	// lockouts and failures outside the observation window start a fresh count.
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO login_attempts (identifier, fail_count, locked_until, last_attempt)
		VALUES (?, 1, ?, ?)
		ON CONFLICT (identifier) DO UPDATE SET
			fail_count = CASE
				WHEN login_attempts.last_attempt <= ? THEN 1
				ELSE login_attempts.fail_count + 1 END,
			locked_until = CASE
				WHEN (CASE WHEN login_attempts.last_attempt <= ? THEN 1
					ELSE login_attempts.fail_count + 1 END) >= ? THEN ?
				ELSE ? END,
			last_attempt = excluded.last_attempt
	`, identifier, initialLock, now, now.Add(-lockout), now.Add(-lockout), maxFailures, now.Add(lockout), time.Time{})
	return err
}

func (s *Store) ClearLoginFailures(ctx context.Context, identifier string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM login_attempts WHERE identifier = ?`, identifier)
	return err
}

func IsNotFound(err error) bool {
	return errors.Is(err, sql.ErrNoRows)
}

func WrapAuthError(action string, err error) error {
	return fmt.Errorf("%s: %w", action, err)
}
