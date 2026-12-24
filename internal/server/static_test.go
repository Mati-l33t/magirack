package server

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestStaticFiles(t *testing.T) {
	model := strings.Repeat("vertex ", 500)
	handler := staticFiles(fstest.MapFS{
		"index.html":          {Data: []byte("<!doctype html>")},
		"assets/app-1a2b.js":  {Data: []byte(strings.Repeat("code ", 200))},
		"models/server.glb":   {Data: []byte(model)},
		"textures/holes.webp": {Data: []byte(strings.Repeat("dots ", 200))},
	})
	get := func(path string, header map[string]string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodGet, path, nil)
		for name, value := range header {
			request.Header.Set(name, value)
		}
		answer := httptest.NewRecorder()
		handler.ServeHTTP(answer, request)
		return answer
	}
	gzipped := map[string]string{"Accept-Encoding": "gzip, deflate, br"}

	t.Run("sends a small copy that unpacks to the original", func(t *testing.T) {
		answer := get("/models/server.glb", gzipped)
		if answer.Header().Get("Content-Encoding") != "gzip" || answer.Body.Len() >= len(model) {
			t.Fatalf("got %d bytes with encoding %q", answer.Body.Len(), answer.Header().Get("Content-Encoding"))
		}
		reader, err := gzip.NewReader(answer.Body)
		if err != nil {
			t.Fatal(err)
		}
		if content, _ := io.ReadAll(reader); !bytes.Equal(content, []byte(model)) {
			t.Error("the content changed")
		}
	})

	t.Run("sends the original to others", func(t *testing.T) {
		for _, encoding := range []string{"", "br", "gzip;q=0"} {
			answer := get("/models/server.glb", map[string]string{"Accept-Encoding": encoding})
			if answer.Header().Get("Content-Encoding") != "" || answer.Body.String() != model {
				t.Errorf("%q got an encoded file", encoding)
			}
		}
		if answer := get("/textures/holes.webp", gzipped); answer.Header().Get("Content-Encoding") != "" {
			t.Error("a picture was compressed again")
		}
	})

	t.Run("does not send an unchanged file again", func(t *testing.T) {
		first := get("/models/server.glb", gzipped)
		again := get("/models/server.glb", map[string]string{"Accept-Encoding": "gzip", "If-None-Match": first.Header().Get("ETag")})
		if again.Code != http.StatusNotModified || again.Body.Len() != 0 {
			t.Errorf("got status %d with %d bytes", again.Code, again.Body.Len())
		}
	})

	t.Run("lets browsers keep files with a hash in their name", func(t *testing.T) {
		for path, want := range map[string]string{"/": "no-cache", "/models/server.glb": "no-cache", "/assets/app-1a2b.js": "public, max-age=31536000, immutable"} {
			if got := get(path, nil).Header().Get("Cache-Control"); got != want {
				t.Errorf("%s has %q", path, got)
			}
		}
	})

	t.Run("knows only files", func(t *testing.T) {
		for _, path := range []string{"/missing.js", "/assets/", "/../server.go"} {
			if code := get(path, nil).Code; code != http.StatusNotFound {
				t.Errorf("%s got status %d", path, code)
			}
		}
	})
}
