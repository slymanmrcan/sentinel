package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/slymanmrcan/sentinel/internal/config"
	"github.com/slymanmrcan/sentinel/internal/store"
)

func TestSafeUserRemovesPasswordHash(t *testing.T) {
	user := store.User{ID: "u1", Login: "admin", PasswordHash: "secret"}
	safe := safeUser(user)
	if safe.PasswordHash != "" {
		t.Fatal("safeUser retained password hash")
	}
	if safe.ID != user.ID || safe.Login != user.Login {
		t.Fatal("safeUser changed public fields")
	}
}

func TestHashTokenIsStableAndDoesNotReturnRawToken(t *testing.T) {
	first := hashToken("session-token")
	second := hashToken("session-token")
	if first != second {
		t.Fatal("hashToken is not stable")
	}
	if first == "session-token" {
		t.Fatal("hashToken returned raw token")
	}
}

func TestCSRFUsesSessionBoundToken(t *testing.T) {
	service := &Service{}
	principal := Principal{CSRFToken: "expected-token"}
	if !service.ValidCSRF(principal, "expected-token") {
		t.Fatal("ValidCSRF rejected the session token")
	}
	if service.ValidCSRF(principal, "different-token") {
		t.Fatal("ValidCSRF accepted a different token")
	}
}

func TestOriginHeadersAreIgnoredUnlessProxyTrustIsEnabled(t *testing.T) {
	request := httptest.NewRequest("POST", "http://sentinel.local/api/logs", nil)
	request.Host = "sentinel.local"
	request.Header.Set("Origin", "https://monitor.example")
	request.Header.Set("X-Forwarded-Host", "monitor.example")
	request.Header.Set("X-Forwarded-Proto", "https")

	untrusted := &Service{cfg: config.Config{}}
	if untrusted.ClientOriginAllowed(request) {
		t.Fatal("ClientOriginAllowed trusted forwarded headers by default")
	}

	trusted := &Service{cfg: config.Config{TrustProxyHeaders: true}}
	if !trusted.ClientOriginAllowed(request) {
		t.Fatal("ClientOriginAllowed rejected configured trusted proxy headers")
	}
}

func TestOriginAllowsTLSTerminationWhenPublicHostIsPreserved(t *testing.T) {
	request := httptest.NewRequest("POST", "http://monitor.example/api/auth/login", nil)
	request.Host = "monitor.example"
	request.Header.Set("Origin", "https://monitor.example")

	service := &Service{cfg: config.Config{CookieSecure: false, TrustProxyHeaders: false}}
	if !service.ClientOriginAllowed(request) {
		t.Fatal("ClientOriginAllowed coupled origin validation to the cookie secure setting")
	}
}

func TestExplicitAllowedOriginSupportsRewrittenProxyHost(t *testing.T) {
	request := httptest.NewRequest("POST", "http://sentinel:8000/api/auth/login", nil)
	request.Host = "sentinel:8000"
	request.Header.Set("Origin", "https://monitor.example")

	service := &Service{cfg: config.Config{AllowedOrigins: []string{"https://monitor.example"}}}
	if !service.ClientOriginAllowed(request) {
		t.Fatal("ClientOriginAllowed rejected an explicitly allowed public origin")
	}
}

func TestPasswordLength(t *testing.T) {
	tests := []struct {
		password string
		want     bool
	}{
		{password: "1234567", want: false},
		{password: "12345678", want: true},
		{password: "güçlü-şifre", want: true},
		{password: string(make([]byte, 73)), want: false},
	}
	for _, test := range tests {
		if got := validPasswordLength(test.password); got != test.want {
			t.Fatalf("validPasswordLength(%q) = %t, want %t", test.password, got, test.want)
		}
	}
}

func TestBootstrapCredentialsSynchronizeExistingAdmin(t *testing.T) {
	ctx := context.Background()
	dataStore, err := store.Open(filepath.Join(t.TempDir(), "auth.db"))
	if err != nil {
		t.Fatalf("store.Open() error = %v", err)
	}
	t.Cleanup(func() { _ = dataStore.Close() })

	firstConfig := config.Config{
		AdminLogin:    "admin@sentinel.local",
		AdminName:     "Sentinel Admin",
		AdminPassword: "first-password",
		SessionTTL:    time.Hour,
	}
	first, err := New(ctx, dataStore, firstConfig)
	if err != nil {
		t.Fatalf("first New() error = %v", err)
	}
	request := httptest.NewRequest(http.MethodPost, "http://sentinel.local/api/auth/login", nil)
	request.RemoteAddr = "127.0.0.1:1234"
	_, token, err := first.Login(ctx, request, firstConfig.AdminLogin, firstConfig.AdminPassword)
	if err != nil {
		t.Fatal(err)
	}

	updatedConfig := firstConfig
	updatedConfig.AdminLogin = "admin"
	if _, err := New(ctx, dataStore, updatedConfig); err != nil {
		t.Fatal(err)
	}
	if session, err := dataStore.SessionByTokenHash(ctx, hashToken(token)); err != nil || session.User.Login != "admin" {
		t.Fatalf("profile-only sync should preserve the session with updated login: %v", err)
	}
	updatedConfig.AdminPassword = "second-password"
	service, err := New(ctx, dataStore, updatedConfig)
	if err != nil {
		t.Fatalf("second New() error = %v", err)
	}
	if _, err := dataStore.UserByLogin(ctx, "admin@sentinel.local"); !store.IsNotFound(err) {
		t.Fatalf("old login lookup error = %v, want not found", err)
	}

	if _, err := dataStore.SessionByTokenHash(ctx, hashToken(token)); !store.IsNotFound(err) {
		t.Fatalf("session after bootstrap password change: %v", err)
	}
	if _, _, err := service.Login(ctx, request, "admin", "second-password"); err != nil {
		t.Fatalf("Login() with synchronized credentials error = %v", err)
	}
	if _, _, err := service.Login(ctx, request, "admin", "first-password"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("Login() with old password error = %v, want ErrInvalidCredentials", err)
	}
}

func TestChangePasswordRevokesConcurrentLogins(t *testing.T) {
	ctx := t.Context()
	db, err := store.Open(filepath.Join(t.TempDir(), "auth.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	cfg := config.Config{AdminLogin: "admin", AdminPassword: "old-password", SessionTTL: time.Hour}
	service, err := New(ctx, db, cfg)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	result, token, err := service.Login(ctx, req, cfg.AdminLogin, cfg.AdminPassword)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		done <- service.ChangePassword(ctx, Principal{User: result.User}, cfg.AdminPassword, "new-password")
	}()
	tokens := []string{token}
	for range 4 {
		_, tok, err := service.Login(ctx, req, cfg.AdminLogin, cfg.AdminPassword)
		var limit *LockoutError
		if errors.Is(err, ErrInvalidCredentials) || errors.As(err, &limit) {
			break
		}
		if err != nil {
			t.Error(err)
			break
		}
		tokens = append(tokens, tok)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	for _, tok := range tokens {
		if _, err := db.SessionByTokenHash(ctx, hashToken(tok)); !store.IsNotFound(err) {
			t.Fatalf("old-password session after password change: %v", err)
		}
	}
	if _, _, err := service.Login(ctx, req, cfg.AdminLogin, cfg.AdminPassword); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("old password login: %v", err)
	}
	if _, _, err := service.Login(ctx, req, cfg.AdminLogin, "new-password"); err != nil {
		t.Fatal(err)
	}
}

func TestSessionCookieSecurityAttributes(t *testing.T) {
	service := &Service{cfg: config.Config{CookieSecure: true, SessionTTL: time.Hour}}
	recorder := httptest.NewRecorder()
	service.SetSessionCookie(recorder, "opaque-token")

	cookies := recorder.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("cookie count = %d, want 1", len(cookies))
	}
	cookie := cookies[0]
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteStrictMode {
		t.Fatalf("unexpected cookie security attributes: %#v", cookie)
	}
}
