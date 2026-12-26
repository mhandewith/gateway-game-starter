package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestApplicationVersionAndAssets(t *testing.T) {
	svc, _, _ := testService(t, false)
	handler := svc.handler()
	get := func(path string) *httptest.ResponseRecorder {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		return response
	}
	response := get(gameAPIBase + "/version")
	var version map[string]string
	if err := json.Unmarshal(response.Body.Bytes(), &version); err != nil {
		t.Fatal(err)
	}
	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" ||
		len(version["build"]) != 64 || version["version"] == "" {
		t.Fatalf("version endpoint: %d %v %v", response.Code, response.Header(), version)
	}
	page := get(gameBase + "/")
	prefix := "_build/" + version["build"] + "/"
	if page.Code != http.StatusOK || page.Header().Get("Cache-Control") != "no-store" ||
		!strings.Contains(page.Body.String(), prefix+"app.js") ||
		!strings.Contains(page.Body.String(), prefix+"styles.css") {
		t.Fatalf("HTML did not use the running build: %d %v", page.Code, page.Header())
	}
	for _, asset := range []string{"app.js", "styles.css", "version-monitor.js", "version-monitor.css"} {
		response := get(gameBase + "/" + prefix + asset)
		if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "public, max-age=31536000, immutable" {
			t.Fatalf("asset %s: %d %v", asset, response.Code, response.Header())
		}
	}
}
