package server

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"
)

func init() {
	mime.AddExtensionType(".webmanifest", "application/manifest+json")
	mime.AddExtensionType(".glb", "model/gltf-binary")
}

// compressible lists the files that get much smaller. Pictures and fonts are
// compressed already.
var compressible = map[string]bool{
	".html": true, ".js": true, ".css": true, ".svg": true, ".glb": true, ".webmanifest": true, ".json": true,
}

// staticFile is a file of the app with its fingerprint. The compressed copy is
// made when a browser asks for it for the first time.
type staticFile struct {
	content []byte
	tag     string
	small   func() []byte
}

func newStaticFile(name string, content []byte) *staticFile {
	sum := sha256.Sum256(content)
	return &staticFile{
		content: content,
		tag:     hex.EncodeToString(sum[:12]),
		small: sync.OnceValue(func() []byte {
			if !compressible[path.Ext(name)] {
				return nil
			}
			var out bytes.Buffer
			writer, _ := gzip.NewWriterLevel(&out, gzip.BestCompression)
			writer.Write(content)
			writer.Close()
			if out.Len() >= len(content) {
				return nil
			}
			return out.Bytes()
		}),
	}
}

// staticFiles serves the app. File names in assets contain a hash of their
// content, so browsers can keep them. Everything else is checked again, and
// only sent again when its fingerprint has changed.
func staticFiles(files fs.FS) http.Handler {
	known := map[string]*staticFile{}
	fs.WalkDir(files, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := fs.ReadFile(files, name)
		if err == nil {
			known[name] = newStaticFile(name, content)
		}
		return err
	})

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if name == "" {
			name = "index.html"
		}
		file, ok := known[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		header := w.Header()
		if strings.HasPrefix(name, "assets/") {
			header.Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			header.Set("Cache-Control", "no-cache")
		}
		header.Set("Vary", "Accept-Encoding")
		content, tag := file.content, file.tag
		if acceptsGzip(r) {
			if small := file.small(); small != nil {
				content, tag = small, tag+"-gzip"
				header.Set("Content-Encoding", "gzip")
			}
		}
		header.Set("ETag", `"`+tag+`"`)
		http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(content))
	})
}

func acceptsGzip(r *http.Request) bool {
	// Parts of a file are counted in the original.
	if r.Header.Get("Range") != "" {
		return false
	}
	for _, encoding := range strings.Split(r.Header.Get("Accept-Encoding"), ",") {
		name, quality, _ := strings.Cut(strings.TrimSpace(encoding), ";")
		if name == "gzip" && strings.ReplaceAll(quality, " ", "") != "q=0" {
			return true
		}
	}
	return false
}
