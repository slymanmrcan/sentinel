package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/slymanmrcan/sentinel/internal/auth"
	"github.com/slymanmrcan/sentinel/internal/store"
)

const routeTestCSRF = "route-test-csrf-token"

// publicRoutes are the only patterns that may answer without a session. The
// static handler serves the login page and embedded assets and redirects the
// dashboard itself to /login. Any other pattern registered in routes() must
// require a session; a new public route has to be added here deliberately.
var publicRoutes = map[string]bool{
	"GET /healthz":         true,
	"POST /api/auth/login": true,
	"/":                    true,
}

var routeWildcard = regexp.MustCompile(`\{[^}]+\}`)

// registeredRoutes reads the patterns registered in routes(), so a route
// added later is covered without editing this file.
func registeredRoutes(t *testing.T) []string {
	t.Helper()
	source, err := os.ReadFile("server.go")
	if err != nil {
		t.Fatal(err)
	}
	var patterns []string
	for _, match := range regexp.MustCompile(`mux\.Handle(?:Func)?\(\s*"([^"]+)"`).FindAllSubmatch(source, -1) {
		patterns = append(patterns, string(match[1]))
	}
	if len(patterns) < 20 || !slices.Contains(patterns, "GET /api/metrics/realtime") {
		t.Fatalf("route registrations not found in server.go: %v", patterns)
	}
	return patterns
}

func routeRequest(pattern string) (method, path string) {
	method, path, _ = strings.Cut(pattern, " ")
	return method, routeWildcard.ReplaceAllString(path, "sentinel.service")
}

func routeTestSession(t *testing.T, server *Server) *http.Cookie {
	t.Helper()
	ctx := context.Background()
	user, err := server.store.FirstAdmin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	raw := "route-test-session"
	hash := sha256.Sum256([]byte(raw))
	if err := server.store.CreateSession(ctx, store.Session{
		TokenHash: hex.EncodeToString(hash[:]), CSRFToken: routeTestCSRF, User: user, ExpiresAt: time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	return &http.Cookie{Name: auth.CookieName, Value: raw}
}

func serve(server *Server, request *http.Request) *httptest.ResponseRecorder {
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, request)
	return response
}

func TestEveryNonPublicRouteRequiresSession(t *testing.T) {
	server, _ := loginTestServer(t, false)
	for _, pattern := range registeredRoutes(t) {
		if publicRoutes[pattern] {
			continue
		}
		t.Run(pattern, func(t *testing.T) {
			method, path := routeRequest(pattern)
			for _, cookie := range []*http.Cookie{nil, {Name: auth.CookieName, Value: "forged-session"}} {
				request := httptest.NewRequest(method, path, strings.NewReader("{}"))
				if cookie != nil {
					request.AddCookie(cookie)
				}
				if response := serve(server, request); response.Code != http.StatusUnauthorized {
					t.Fatalf("cookie present=%t: status %d, want 401", cookie != nil, response.Code)
				}
			}
		})
	}
	response := serve(server, httptest.NewRequest(http.MethodGet, "/", nil))
	if response.Code != http.StatusFound || response.Header().Get("Location") != "/login" {
		t.Fatalf("dashboard without session: status %d location %q", response.Code, response.Header().Get("Location"))
	}
}

func TestWriteRoutesRejectMissingCSRFAndForeignOrigin(t *testing.T) {
	server, _ := loginTestServer(t, false)
	cookie := routeTestSession(t, server)
	ctx := context.Background()
	if err := server.store.InsertLog(ctx, store.LogEntry{Timestamp: time.Now(), Level: "INFO", Message: "route-test-marker", Source: "test"}); err != nil {
		t.Fatal(err)
	}
	writes := 0
	for _, pattern := range registeredRoutes(t) {
		method, path := routeRequest(pattern)
		if publicRoutes[pattern] || !isWrite(method) {
			continue
		}
		writes++
		t.Run(pattern, func(t *testing.T) {
			for _, tc := range []struct{ name, token, origin string }{
				{"missing token", "", ""},
				{"wrong token", strings.Repeat("x", len(routeTestCSRF)), ""},
				{"foreign origin", routeTestCSRF, "https://evil.example"},
			} {
				request := httptest.NewRequest(method, path, strings.NewReader("{}"))
				request.AddCookie(cookie)
				if tc.token != "" {
					request.Header.Set("X-CSRF-Token", tc.token)
				}
				if tc.origin != "" {
					request.Header.Set("Origin", tc.origin)
				}
				if response := serve(server, request); response.Code != http.StatusForbidden {
					t.Fatalf("%s: status %d, want 403", tc.name, response.Code)
				}
			}
		})
	}
	if writes == 0 {
		t.Fatal("no write routes found")
	}
	// Rejected writes must not reach handlers: logout and password changes
	// would revoke the session and DELETE /api/logs would clear the marker.
	request := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	request.AddCookie(cookie)
	if response := serve(server, request); response.Code != http.StatusOK {
		t.Fatalf("session revoked by a rejected write: status %d", response.Code)
	}
	entries, err := server.store.Logs(ctx, "ALL", "route-test-marker", 10)
	if err != nil || len(entries) != 1 {
		t.Fatalf("event history changed by a rejected write: %+v %v", entries, err)
	}
}

func TestReadRoutesRespondWithValidSession(t *testing.T) {
	server, _ := loginTestServer(t, false)
	cookie := routeTestSession(t, server)
	for _, pattern := range registeredRoutes(t) {
		method, path := routeRequest(pattern)
		if publicRoutes[pattern] || method != http.MethodGet {
			continue
		}
		t.Run(pattern, func(t *testing.T) {
			request := httptest.NewRequest(method, path, nil)
			request.AddCookie(cookie)
			want := http.StatusOK
			if routeWildcard.MatchString(pattern) {
				// Journal access is limited to allowlisted units; none are configured here.
				want = http.StatusNotFound
			}
			if response := serve(server, request); response.Code != want {
				t.Fatalf("status %d, want %d: %s", response.Code, want, response.Body.String())
			}
		})
	}
}
