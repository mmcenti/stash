package webui

import (
	"bytes"
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

//go:embed all:assets
var embedded embed.FS

func Handler() http.Handler {
	return FromFS(embedded)
}

func FromFS(assets fs.FS) http.Handler {
	clientRoutes := []string{"/w", "/app", "/admin", "/login", "/tracker"}
	sub, e := fs.Sub(assets, "assets")
	if e != nil {
		panic(e)
	}
	files := http.FileServer(http.FS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" && r.Method != "HEAD" || r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/") {
			http.NotFound(w, r)
			return
		}
		isSharedWishlist := strings.HasPrefix(r.URL.Path, "/w/")
		isTracker := r.URL.Path == "/tracker" || strings.HasPrefix(r.URL.Path, "/tracker/")
		if isSharedWishlist || isTracker {
			w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		}
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name == "" {
			name = "index.html"
		}
		if strings.HasPrefix(name, "_app/immutable/") {
			w.Header().Set("Cache-Control", "public,max-age=31536000,immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		if info, e := fs.Stat(sub, name); e == nil && !info.IsDir() {
			files.ServeHTTP(w, r)
			return
		}
		if _, e := fs.Stat(sub, name+".html"); e == nil {
			data, _ := fs.ReadFile(sub, name+".html")
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			if r.Method != "HEAD" {
				w.Write(data)
			}
			return
		}
		spa := r.URL.Path == "/"
		for _, prefix := range clientRoutes {
			if r.URL.Path == prefix || strings.HasPrefix(r.URL.Path, prefix+"/") {
				spa = true
			}
		}
		if spa {
			data, e := fs.ReadFile(sub, "200.html")
			if e == nil {
				if isSharedWishlist || isTracker {
					data = bytes.Replace(data, []byte("<head>"), []byte(`<head><meta name="robots" content="noindex, nofollow">`), 1)
				}
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				if r.Method != "HEAD" {
					w.Write(data)
				}
				return
			}
		}
		http.NotFound(w, r)
	})
}
