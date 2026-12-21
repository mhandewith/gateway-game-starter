package gateway

import (
	"bytes"
	"encoding/json"
	"errors"
	"image/png"
	"net/http"
	"strconv"
)

const (
	AssetSourcePath    = "/.well-known/gateway-assets"
	MaxAssetImages     = 16
	MaxAssetImageBytes = 256 * 1024
	maxAssetVersion    = 9007199254740991
)

// AssetLibrary is an immutable application-owned default image set. The game
// can use the same bytes locally while Gateway copies the selected baseline.
type AssetLibrary struct {
	images   map[string][]byte
	response []byte
}

type assetSourceEnvelope struct {
	SchemaVersion int         `json:"schemaVersion"`
	Application   string      `json:"application"`
	AssetBundle   assetBundle `json:"assetBundle"`
}

type assetBundle struct {
	Version int64             `json:"version"`
	Images  map[string][]byte `json:"images"`
}

// NewAssetLibrary validates and snapshots the complete Gateway-selected set.
// Call it once during startup; ServeHTTP never reads files or re-encodes PNGs.
func NewAssetLibrary(application string, version int64, images map[string][]byte) (*AssetLibrary, error) {
	if !slugPattern.MatchString(application) || len(application) > 64 || version < 1 || version > maxAssetVersion || len(images) < 1 || len(images) > MaxAssetImages {
		return nil, errors.New("invalid asset library")
	}
	owned := make(map[string][]byte, len(images))
	for key, data := range images {
		if !slugPattern.MatchString(key) || len(key) > 64 || len(data) < 1 || len(data) > MaxAssetImageBytes {
			return nil, errors.New("invalid asset library")
		}
		config, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil || config.Width < 1 || config.Width > 1024 || config.Height < 1 || config.Height > 1024 {
			return nil, errors.New("invalid asset library")
		}
		if _, err := png.Decode(bytes.NewReader(data)); err != nil {
			return nil, errors.New("invalid asset library")
		}
		owned[key] = bytes.Clone(data)
	}
	response, err := json.Marshal(assetSourceEnvelope{
		SchemaVersion: 1,
		Application:   application,
		AssetBundle:   assetBundle{Version: version, Images: owned},
	})
	if err != nil {
		return nil, err
	}
	return &AssetLibrary{images: owned, response: response}, nil
}

// Image returns a copy suitable for the game's standalone renderer or local
// fallback route. It is the same content published in the source response.
func (l *AssetLibrary) Image(key string) ([]byte, bool) {
	if l == nil {
		return nil, false
	}
	data, ok := l.images[key]
	return bytes.Clone(data), ok
}

// ServeHTTP implements the internal app-to-Gateway pull contract. It contains
// no player data or credentials and behaves the same in standalone mode.
func (l *AssetLibrary) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if l == nil || r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Length", strconv.Itoa(len(l.response)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(l.response)
}
