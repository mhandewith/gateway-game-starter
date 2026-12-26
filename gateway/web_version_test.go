package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestVersionedWeb(t *testing.T) {
	files := fstest.MapFS{
		"index.html": {Data: []byte(`<meta name="game-build" content="__GAME_BUILD__"><script type="module" src="_build/__GAME_BUILD__/app.js"></script> __GAME_REVISION__`)},
		"app.js":     {Data: []byte("import './lib.js';")},
		"lib.js":     {Data: []byte("export const value = 1;")},
	}
	server, err := NewVersionedWeb(files, files, "commit-a")
	if err != nil {
		t.Fatal(err)
	}
	get := func(path string) *httptest.ResponseRecorder {
		response := httptest.NewRecorder()
		server.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		return response
	}
	page := get("/")
	if page.Code != http.StatusOK || page.Header().Get("Cache-Control") != "no-store" ||
		!strings.Contains(page.Body.String(), "_build/"+server.Build()+"/app.js") ||
		!strings.Contains(page.Body.String(), "commit-a") || strings.Contains(page.Body.String(), "__GAME_") {
		t.Fatalf("unexpected HTML: %d %v %s", page.Code, page.Header(), page.Body)
	}
	for _, name := range []string{"app.js", "lib.js"} {
		response := get("/_build/" + server.Build() + "/" + name)
		if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "public, max-age=31536000, immutable" ||
			response.Body.String() != string(files[name].Data) {
			t.Fatalf("unexpected versioned resource %s: %d %v", name, response.Code, response.Header())
		}
	}
	if response := get("/app.js"); response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-cache, must-revalidate" {
		t.Fatalf("unexpected legacy resource: %d %v", response.Code, response.Header())
	}
	for _, path := range []string{"/_build/old/app.js", "/_build/" + server.Build() + "/missing.js", "/_build/" + server.Build() + "/index.html"} {
		if response := get(path); response.Code != http.StatusNotFound || response.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("unexpected missing resource %s: %d %v", path, response.Code, response.Header())
		}
	}
	response := httptest.NewRecorder()
	server.Version(response, httptest.NewRequest(http.MethodGet, "/version", nil))
	var version map[string]string
	if err := json.Unmarshal(response.Body.Bytes(), &version); err != nil {
		t.Fatal(err)
	}
	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" ||
		version["version"] != "commit-a" || version["build"] != server.Build() {
		t.Fatalf("unexpected version: %d %v %v", response.Code, response.Header(), version)
	}
	other, err := NewVersionedWeb(files, files, "commit-b")
	if err != nil || other.Build() == server.Build() {
		t.Fatal("new commit must produce a new build")
	}
	files["lib.js"] = &fstest.MapFile{Data: []byte("export const value = 2;")}
	other, err = NewVersionedWeb(files, files, "commit-a")
	if err != nil || other.Build() == server.Build() {
		t.Fatal("dependency-only modification must produce a new build")
	}
}
