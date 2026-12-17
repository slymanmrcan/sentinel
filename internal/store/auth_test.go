package store

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestFailedLogoutBlocksSessionAfterDatabaseRecovery(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "logout.db")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	user := User{ID: "user", Login: "admin", PasswordHash: "hash", Role: "admin", CreatedAt: time.Now()}
	if err := db.CreateUser(ctx, user); err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{"logout", "other"} {
		if err := db.CreateSession(ctx, Session{User: user, TokenHash: token, ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
			t.Fatal(err)
		}
	}
	// Fail the delete without affecting reads or the other session.
	failed, cancel := context.WithCancel(ctx)
	cancel()
	if err := db.DeleteSession(failed, "logout"); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected a failed delete, got %v", err)
	}
	var count int
	if err := db.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sessions").Scan(&count); err != nil || count != 2 {
		t.Fatalf("expected both rows to survive the failed delete, got %d: %v", count, err)
	}
	if _, err := db.SessionByTokenHash(ctx, "logout"); !IsNotFound(err) {
		t.Fatalf("a logged-out token was accepted after recovery: %v", err)
	}
	if _, err := db.SessionByTokenHash(ctx, "other"); err != nil {
		t.Fatalf("unrelated session denied: %v", err)
	}
	if err := db.Prune(ctx); err != nil {
		t.Fatal(err)
	}
	if err := db.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sessions WHERE token_hash = 'logout'").Scan(&count); err != nil || count != 0 {
		t.Fatalf("pending logout was not persisted, count %d: %v", count, err)
	}
	// A graceful shutdown should also flush a failure before the next prune.
	if err := db.DeleteSession(failed, "other"); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected a failed delete, got %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reopened.Close() })
	for _, token := range []string{"logout", "other"} {
		if _, err := reopened.SessionByTokenHash(ctx, token); !IsNotFound(err) {
			t.Fatalf("logged-out session survived graceful shutdown: %v", err)
		}
	}
}

func TestUpdateCredentialsRollsBackOnRevocationFailure(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "auth.db")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	user := User{ID: "u1", Login: "admin", PasswordHash: "old", Role: "admin", CreatedAt: time.Now()}
	if err := db.CreateUser(ctx, user); err != nil {
		t.Fatal(err)
	}
	session := Session{User: user, TokenHash: "token", ExpiresAt: time.Now().Add(time.Hour)}
	if err := db.CreateSession(ctx, session); err != nil {
		t.Fatal(err)
	}
	// Make only the second statement fail, keeping the original session intact.
	if _, err := db.db.ExecContext(ctx, "ALTER TABLE sessions RENAME TO saved_sessions"); err != nil {
		t.Fatal(err)
	}
	updated := user
	updated.Name, updated.PasswordHash = "new name", "new"
	if err := db.UpdateCredentials(ctx, updated, user.PasswordHash); err == nil {
		t.Fatal("credential update succeeded without revoking sessions")
	}
	if _, err := db.db.ExecContext(ctx, "ALTER TABLE saved_sessions RENAME TO sessions"); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reopened.Close() })
	got, err := reopened.SessionByTokenHash(ctx, session.TokenHash)
	if err != nil || got.User.PasswordHash != user.PasswordHash || got.User.Name != user.Name {
		t.Fatalf("credentials or session changed despite rollback: %v", err)
	}
	if err := reopened.UpdateCredentials(ctx, updated, user.PasswordHash); err != nil {
		t.Fatal(err)
	}
	if _, err := reopened.SessionByTokenHash(ctx, session.TokenHash); !IsNotFound(err) {
		t.Fatalf("session survived retry: %v", err)
	}
	if err := reopened.UpdateCredentials(ctx, user, user.PasswordHash); !IsNotFound(err) {
		t.Fatalf("stale password update: %v", err)
	}
}

func TestLoginFailuresAreAtomicAndExpire(t *testing.T) {
	ctx := context.Background()
	db, err := Open(filepath.Join(t.TempDir(), "attempts.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	const key = "ip:192.0.2.1"
	var workers sync.WaitGroup
	for i := 0; i < 5; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			if err := db.RegisterLoginFailure(ctx, key, 5, 15*time.Minute); err != nil {
				t.Error(err)
			}
		}()
	}
	workers.Wait()
	remaining, err := db.LockoutRemaining(ctx, key)
	if err != nil || remaining < 14*time.Minute {
		t.Fatalf("lockout = %v, %v", remaining, err)
	}
	var count int
	if err := db.db.QueryRowContext(ctx, "SELECT fail_count FROM login_attempts WHERE identifier = ?", key).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 5 {
		t.Fatalf("concurrent failure count = %d, want 5", count)
	}
	if _, err := db.db.ExecContext(ctx, `UPDATE login_attempts SET last_attempt = now() - INTERVAL 16 MINUTE, locked_until = now() - INTERVAL 1 MINUTE WHERE identifier = ?`, key); err != nil {
		t.Fatal(err)
	}
	if err := db.RegisterLoginFailure(ctx, key, 5, 15*time.Minute); err != nil {
		t.Fatal(err)
	}
	if remaining, err := db.LockoutRemaining(ctx, key); err != nil || remaining != 0 {
		t.Fatalf("expired lockout immediately reactivated: %v, %v", remaining, err)
	}
	if err := db.db.QueryRowContext(ctx, "SELECT fail_count FROM login_attempts WHERE identifier = ?", key).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("fresh failure count = %d, want 1", count)
	}
}

func TestPruneRemovesOldLoginAttemptsAndPreservesActiveLockouts(t *testing.T) {
	ctx := context.Background()
	db, err := Open(filepath.Join(t.TempDir(), "prune.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	for _, key := range []string{"old", "locked", "recent"} {
		if err := db.RegisterLoginFailure(ctx, key, 5, 15*time.Minute); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.db.ExecContext(ctx, `UPDATE login_attempts SET last_attempt = now() - INTERVAL 2 DAY WHERE identifier IN ('old', 'locked')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.db.ExecContext(ctx, `UPDATE login_attempts SET locked_until = now() + INTERVAL 5 MINUTE WHERE identifier = 'locked'`); err != nil {
		t.Fatal(err)
	}
	if err := db.Prune(ctx); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"old", "locked", "recent"} {
		var count int
		if err := db.db.QueryRowContext(ctx, "SELECT count(*) FROM login_attempts WHERE identifier = ?", key).Scan(&count); err != nil {
			t.Fatal(err)
		}
		want := 1
		if key == "old" {
			want = 0
		}
		if count != want {
			t.Errorf("remaining rows for %s = %d, want %d", key, count, want)
		}
	}
}
