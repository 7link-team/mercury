package httpserver

import (
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"sevenlink.im/pkg/extension/huma/respx"
)

// The inline theme bootstrap is identical in all three Vite entry points.
const webCSP = "default-src 'self'; script-src 'self' 'sha256-lFmsXixOqIIHbZTYH+grWWcgYTpGYKA/4aAmcr/CHwx4='; " +
	"style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; font-src 'self' https://fonts.gstatic.com; " +
	"img-src 'self' data: blob: https:; media-src 'self' blob:; " +
	"connect-src 'self' https://*.agora.io:* wss://*.agora.io:* https://*.sd-rtn.com:* wss://*.sd-rtn.com:*; " +
	"worker-src 'self' blob:; object-src blob:; base-uri 'self'; form-action 'self'; frame-ancestors 'none'"

const webPlaceholder = "<!doctype html><html lang=\"en\"><meta charset=\"utf-8\"><title>Web development</title><p>Web pages are not built. Run npm run dev in web/.</p></html>"

func serveWeb(next http.Handler, files fs.FS) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			next.ServeHTTP(w, r)
			return
		}

		urlPath := r.URL.Path
		if urlPath == "/" {
			w.Header().Add("Vary", "Accept")
			if !respx.PrefersHTML(strings.Join(r.Header.Values("Accept"), ",")) {
				next.ServeHTTP(w, r)
				return
			}
		}
		root, _, _ := strings.Cut(strings.TrimPrefix(urlPath, "/"), "/")
		switch root {
		case "v1", "connection", "docs", "openapi.json", "openapi.yaml", "livez", "readyz", "metrics":
			next.ServeHTTP(w, r)
			return
		}

		header := w.Header()
		header.Set("Content-Security-Policy", webCSP)
		header.Set("Permissions-Policy", "camera=(self), microphone=(self), geolocation=(), payment=(), usb=()")
		header.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("X-Frame-Options", "DENY")

		if urlPath == "/console.html" || urlPath == "/help.html" {
			target := strings.TrimSuffix(urlPath, ".html")
			if r.URL.RawQuery != "" {
				target += "?" + r.URL.RawQuery
			}
			http.Redirect(w, r, target, http.StatusMovedPermanently)
			return
		}

		name := "index.html"
		switch root {
		case "console", "help":
			name = root + ".html"
		case "assets":
			name = strings.TrimPrefix(urlPath, "/")
			if name == "assets" || strings.HasSuffix(name, ".gz") || !fs.ValidPath(name) {
				http.NotFound(w, r)
				return
			}
		default:
			if urlPath == "/"+root && strings.Contains(root, ".") && root != name {
				http.NotFound(w, r)
				return
			}
		}

		if _, err := fs.Stat(files, name); err != nil {
			if !strings.HasPrefix(name, "assets/") {
				if _, err := fs.Stat(files, ".keep"); err == nil {
					header.Set("Content-Type", "text/html; charset=utf-8")
					header.Set("Cache-Control", "no-cache")
					http.ServeContent(w, r, name, time.Time{}, strings.NewReader(webPlaceholder))
					return
				}
			}
			http.NotFound(w, r)
			return
		}

		serveWebFile(w, r, files, name)
	})
}

func serveWebFile(w http.ResponseWriter, r *http.Request, files fs.FS, name string) {
	header := w.Header()
	filename := name
	if _, err := fs.Stat(files, name+".gz"); err == nil {
		header.Add("Vary", "Accept-Encoding")
		if r.Header.Get("Range") == "" && acceptsGzip(r.Header.Values("Accept-Encoding")) {
			filename += ".gz"
		}
	}
	file, err := files.Open(filename)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()
	reader, ok := file.(io.ReadSeeker)
	info, err := file.Stat()
	if !ok || err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}
	if filename != name {
		header.Set("Content-Encoding", "gzip")
	}
	if contentType := mime.TypeByExtension(path.Ext(name)); contentType != "" {
		header.Set("Content-Type", contentType)
	}
	if strings.HasPrefix(name, "assets/") {
		header.Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		header.Set("Cache-Control", "no-cache")
	}
	http.ServeContent(w, r, name, time.Time{}, reader)
}

func acceptsGzip(headers []string) bool {
	for _, header := range headers {
		for item := range strings.SplitSeq(header, ",") {
			name, params, _ := strings.Cut(item, ";")
			if !strings.EqualFold(strings.TrimSpace(name), "gzip") {
				continue
			}
			for param := range strings.SplitSeq(params, ";") {
				key, setting, _ := strings.Cut(strings.TrimSpace(param), "=")
				if key == "q" {
					quality, err := strconv.ParseFloat(strings.TrimSpace(setting), 64)
					return err == nil && quality > 0 && quality <= 1
				}
			}
			return true
		}
	}
	return false
}
