package gateway

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"testing"
)

func assetPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.SetRGBA(0, 0, color.RGBA{R: 80, G: 120, B: 200, A: 255})
	var data bytes.Buffer
	if err := png.Encode(&data, img); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func TestAssetLibraryValidatesAndSnapshotsImages(t *testing.T) {
	data := assetPNG(t)
	library, err := NewAssetLibrary("example-game", 2, map[string][]byte{"player": data})
	if err != nil {
		t.Fatal(err)
	}
	data[0] = 0
	request := httptest.NewRequest(http.MethodGet, AssetSourcePath, nil)
	response := httptest.NewRecorder()
	library.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !bytes.Contains(response.Body.Bytes(), []byte(`"version":2`)) {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	local, ok := library.Image("player")
	if !ok || local[0] == 0 {
		t.Fatal("library did not preserve a local copy")
	}
	local[0] = 0
	again, _ := library.Image("player")
	if again[0] == 0 {
		t.Fatal("caller mutated the library image")
	}

	for _, test := range []struct {
		application string
		version     int64
		images      map[string][]byte
	}{
		{"Bad_Slug", 1, map[string][]byte{"player": assetPNG(t)}},
		{"a" + string(bytes.Repeat([]byte("a"), 64)), 1, map[string][]byte{"player": assetPNG(t)}},
		{"example-game", 0, map[string][]byte{"player": assetPNG(t)}},
		{"example-game", 1, nil},
		{"example-game", 1, map[string][]byte{"Bad_Key": assetPNG(t)}},
		{"example-game", 1, map[string][]byte{"player": []byte("not png")}},
	} {
		if _, err := NewAssetLibrary(test.application, test.version, test.images); err == nil {
			t.Fatalf("accepted invalid library: %#v", test)
		}
	}
}
