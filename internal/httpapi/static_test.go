package httpapi

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPageAssetVersions(t *testing.T) {
	server, _ := loginTestServer(t, false)
	cookie := routeTestSession(t, server)
	for _, page := range []struct {
		path  string
		files []string
	}{
		{"/login", []string{"style.css", "login.js", "favicon.svg", "radar.svg"}},
		{"/", []string{"style.css", "app.js", "favicon.svg", "icons.svg#overview", "vendor/chart.umd.min.js"}},
	} {
		req := httptest.NewRequest(http.MethodGet, page.path, nil)
		if page.path == "/" {
			req.AddCookie(cookie)
		}
		resp := serve(server, req)
		if resp.Code != http.StatusOK || resp.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: status %d, headers %v", page.path, resp.Code, resp.Header())
		}
		html := resp.Body.String()
		for _, ref := range page.files {
			file, _, _ := strings.Cut(ref, "#")
			legacy := serve(server, httptest.NewRequest(http.MethodGet, "/"+file, nil))
			hash := sha256.Sum256(legacy.Body.Bytes())
			prefix := fmt.Sprintf("/assets/%x/", hash[:8])
			if !strings.Contains(html, `="`+prefix+ref+`"`) || strings.Contains(html, `="/`+file) {
				t.Errorf("%s: expected versioned reference to %s", page.path, ref)
				continue
			}
			asset := serve(server, httptest.NewRequest(http.MethodGet, prefix+file, nil))
			if asset.Code != http.StatusOK || asset.Body.String() != legacy.Body.String() ||
				asset.Header().Get("Content-Type") != legacy.Header().Get("Content-Type") ||
				!strings.Contains(asset.Header().Get("Cache-Control"), "immutable") {
				t.Errorf("unexpected response for %s%s: %d %v", prefix, file, asset.Code, asset.Header())
			}
		}
	}
}

func TestNonVersionedResponsesAreNotStored(t *testing.T) {
	server, _ := loginTestServer(t, false)
	for path, status := range map[string]int{
		"/":                                   http.StatusFound,
		"/index.html":                         http.StatusFound,
		"/login/":                             http.StatusOK,
		"/login.html":                         http.StatusOK,
		"/api/auth/me":                        http.StatusUnauthorized,
		"/style.css":                          http.StatusOK,
		"/assets/0000000000000000/style.css":  http.StatusNotFound,
		"/assets/0000000000000000/index.html": http.StatusNotFound,
	} {
		resp := serve(server, httptest.NewRequest(http.MethodGet, path, nil))
		if resp.Code != status || resp.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s: status %d, headers %v", path, resp.Code, resp.Header())
		}
	}
}
