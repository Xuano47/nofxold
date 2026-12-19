package api

import (
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
)

// webDistDir returns the directory holding the built frontend (vite dist).
// Override with WEB_DIST_DIR; defaults to ./web/dist relative to the working dir.
func webDistDir() string {
	if dir := strings.TrimSpace(os.Getenv("WEB_DIST_DIR")); dir != "" {
		return dir
	}
	return "web/dist"
}

// setupStatic serves the built SPA from the same port as the API so a single
// container/process is enough. Unknown non-API paths fall back to index.html.
// If the dist directory does not exist (pure API dev mode) it is a no-op.
func (s *Server) setupStatic() {
	root := webDistDir()
	indexPath := filepath.Join(root, "index.html")
	if _, err := os.Stat(indexPath); err != nil {
		return
	}

	s.router.NoRoute(func(c *gin.Context) {
		reqPath := c.Request.URL.Path

		// Unknown API routes must stay JSON 404, never the SPA shell.
		if reqPath == "/api" || strings.HasPrefix(reqPath, "/api/") {
			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
			return
		}
		if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
			c.AbortWithStatus(http.StatusNotFound)
			return
		}

		// path.Clean on a rooted path neutralises any ../ traversal.
		clean := path.Clean("/" + reqPath)
		if clean != "/" {
			file := filepath.Join(root, filepath.FromSlash(clean))
			if info, err := os.Stat(file); err == nil && !info.IsDir() {
				if strings.HasPrefix(clean, "/assets/") {
					// Vite emits content-hashed filenames under /assets.
					c.Header("Cache-Control", "public, max-age=31536000, immutable")
				}
				c.File(file)
				return
			}
		}

		// SPA fallback: index.html must never be cached so new builds apply.
		c.Header("Cache-Control", "no-cache")
		c.File(indexPath)
	})
}
