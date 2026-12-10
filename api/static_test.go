package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/gin-gonic/gin"
)

func TestMountStaticFS(t *testing.T) {
	gin.SetMode(gin.TestMode)

	srv := &Server{
		router: gin.New(),
	}
	srv.setupRoutes()
	srv.MountStaticFS(fstest.MapFS{
		"index.html":    {Data: []byte("<!doctype html><html><body><div id=\"root\"></div></body></html>")},
		"assets/app.js": {Data: []byte("console.log('nofxold');")},
	})

	t.Run("GET /health returns 200 OK", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/health", nil)
		w := httptest.NewRecorder()
		srv.router.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", w.Code)
		}
		if strings.TrimSpace(w.Body.String()) != "OK" {
			t.Fatalf("expected OK body, got %q", w.Body.String())
		}
	})

	t.Run("GET /api/nonexistent returns 404 JSON instead of SPA fallback", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/nonexistent", nil)
		w := httptest.NewRecorder()
		srv.router.ServeHTTP(w, req)

		if w.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d", w.Code)
		}
		var body map[string]string
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatalf("expected JSON error body, got %q (%v)", w.Body.String(), err)
		}
		if body["error"] != "not found" {
			t.Fatalf("unexpected error payload: %#v", body)
		}
	})

	t.Run("GET /assets/app.js returns static asset with immutable cache header", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/assets/app.js", nil)
		w := httptest.NewRecorder()
		srv.router.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", w.Code)
		}
		if !strings.Contains(w.Header().Get("Cache-Control"), "immutable") {
			t.Fatalf("expected immutable Cache-Control header, got %q", w.Header().Get("Cache-Control"))
		}
		if !strings.Contains(w.Body.String(), "nofxold") {
			t.Fatalf("unexpected asset body: %q", w.Body.String())
		}
	})

	t.Run("GET /dashboard falls back to index.html", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/dashboard", nil)
		w := httptest.NewRecorder()
		srv.router.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", w.Code)
		}
		if !strings.Contains(w.Body.String(), `id="root"`) {
			t.Fatalf("expected index.html body, got %q", w.Body.String())
		}
		if w.Header().Get("Cache-Control") != "no-cache" {
			t.Fatalf("expected no-cache header, got %q", w.Header().Get("Cache-Control"))
		}
	})
}
