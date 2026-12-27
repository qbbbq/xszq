package api

import (
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
)

func registerAdminStatic(r *gin.Engine, dir string) {
	registerStudioWeb(r, dir)
	serve := func(c *gin.Context, name string, home bool) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Frame-Options", "DENY")
		if home {
			c.Header("Cache-Control", "no-store")
			c.Header("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob: https://thumb.wikimedia.org https://upload.wikimedia.org; connect-src 'self' https://www.wikidata.org https://commons.wikimedia.org https://raw.githubusercontent.com; frame-ancestors 'none'; base-uri 'self'; form-action 'self'")
		}
		missing := func() {
			if home {
				c.String(503, "后台页面尚未构建，请先在 admin 目录执行 npm ci 和 npm run build，并检查 ADMIN_WEB_DIR。")
			}
			if !home {
				c.Status(404)
			}
		}
		if dir == "" {
			missing()
			return
		}
		// os.Root prevents symlinks, junctions and platform-specific paths from escaping
		// the configured build directory. ServeContent does not generate directory lists.
		root, err := os.OpenRoot(dir)
		if err != nil {
			missing()
			return
		}
		defer root.Close()
		file, err := root.Open(name)
		if err != nil {
			missing()
			return
		}
		defer file.Close()
		info, err := file.Stat()
		if err != nil || !info.Mode().IsRegular() {
			missing()
			return
		}
		http.ServeContent(c.Writer, c.Request, info.Name(), info.ModTime(), file)
	}
	r.GET("/admin", func(c *gin.Context) { c.Redirect(http.StatusMovedPermanently, "/admin/") })
	r.GET("/admin/", func(c *gin.Context) { serve(c, "index.html", true) })
	r.GET("/admin/assets/*path", func(c *gin.Context) {
		name := strings.TrimPrefix(c.Param("path"), "/")
		if !fs.ValidPath(name) || strings.ContainsAny(name, "\\:") {
			c.Status(404)
			return
		}
		serve(c, "assets/"+name, false)
	})
	r.NoRoute(func(c *gin.Context) {
		if strings.HasPrefix(c.Request.URL.Path, "/admin/api") {
			c.Header("Cache-Control", "no-store")
			c.JSON(404, gin.H{"error": "管理接口不存在"})
			return
		}
		c.Status(404)
	})
}

// Only expose the release's Godot bundle, never arbitrary siblings of the admin root.
func registerStudioWeb(r *gin.Engine, dir string) {
	root := os.Getenv("SKILL_WEB_DIR")
	if root == "" && dir != "" && filepath.Base(dir) == "admin" {
		root = filepath.Join(dir, "..", "public", "play")
	}
	r.GET("/admin/studio/:asset", func(c *gin.Context) {
		name := c.Param("asset")
		switch name {
		case "index.html", "index.js", "index.wasm", "index.pck", "index.png", "index.icon.png", "index.apple-touch-icon.png", "index.audio.worklet.js", "index.audio.position.worklet.js":
		default:
			c.Status(404)
			return
		}
		if root == "" {
			c.Status(404)
			return
		}
		fsRoot, err := os.OpenRoot(root)
		if err != nil {
			c.Status(404)
			return
		}
		defer fsRoot.Close()
		f, err := fsRoot.Open(name)
		if err != nil {
			c.Status(404)
			return
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil || !info.Mode().IsRegular() {
			c.Status(404)
			return
		}
		if name == "index.html" {
			// The GM proxy also adds X-Frame-Options: DENY. Modern browsers use
			// enforced frame-ancestors in preference to conflicting legacy headers.
			c.Header("Content-Security-Policy", "frame-ancestors 'self'")
		}
		c.Header("X-Frame-Options", "SAMEORIGIN")
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("Cache-Control", "no-cache")
		switch filepath.Ext(name) {
		case ".wasm":
			c.Header("Content-Type", "application/wasm")
		case ".js":
			c.Header("Content-Type", "text/javascript")
		case ".pck":
			c.Header("Content-Type", "application/octet-stream")
		}
		http.ServeContent(c.Writer, c.Request, name, info.ModTime(), f)
	})
}
