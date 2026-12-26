package gateway

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"html"
	"io/fs"
	"net/http"
	"strings"
	"time"
)

// VersionedWeb serves an uncached HTML shell and an immutable, build-specific
// directory of static assets. Relative JS imports and CSS URLs inherit that
// directory, so updating an entry script also updates all of its dependencies.
type VersionedWeb struct {
	root    fs.FS
	page    []byte
	version string
	build   string
}

// NewVersionedWeb fingerprints the embedded resources as well as the build
// revision. Local builds without a Git SHA still get fresh asset URLs.
func NewVersionedWeb(root, fingerprint fs.FS, revision string) (*VersionedWeb, error) {
	digest := sha256.New()
	digest.Write([]byte(revision))
	digest.Write([]byte{0})
	err := fs.WalkDir(fingerprint, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		data, err := fs.ReadFile(fingerprint, path)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		digest.Write([]byte(path))
		digest.Write([]byte{0})
		digest.Write(sum[:])
		return nil
	})
	if err != nil {
		return nil, err
	}
	build := hex.EncodeToString(digest.Sum(nil))
	page, err := fs.ReadFile(root, "index.html")
	if err != nil {
		return nil, err
	}
	if !bytes.Contains(page, []byte("__GAME_BUILD__")) {
		return nil, errors.New("index.html is missing the game build placeholder")
	}
	page = bytes.ReplaceAll(page, []byte("__GAME_BUILD__"), []byte(build))
	page = bytes.ReplaceAll(page, []byte("__GAME_REVISION__"), []byte(html.EscapeString(revision)))
	return &VersionedWeb{root: root, page: page, version: revision, build: build}, nil
}

// Version serves public deployment metadata, never account or save information.
func (s *VersionedWeb) Version(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_ = json.NewEncoder(w).Encode(struct {
		Version string `json:"version"`
		Build   string `json:"build"`
	}{s.version, s.build})
}

func (s *VersionedWeb) Build() string { return s.build }

func (s *VersionedWeb) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	path := strings.TrimPrefix(r.URL.Path, "/")
	if path == "" || path == "index.html" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		http.ServeContent(w, r, "index.html", time.Time{}, bytes.NewReader(s.page))
		return
	}
	versioned := strings.HasPrefix(path, "_build/")
	if versioned {
		prefix := "_build/" + s.build + "/"
		if !strings.HasPrefix(path, prefix) {
			// Never serve new bytes under an old immutable URL.
			http.NotFound(w, r)
			return
		}
		path = strings.TrimPrefix(path, prefix)
	}
	if !fs.ValidPath(path) || path == "." || strings.HasSuffix(strings.ToLower(path), ".html") {
		http.NotFound(w, r)
		return
	}
	info, err := fs.Stat(s.root, path)
	if err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}
	data, err := fs.ReadFile(s.root, path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if versioned {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache, must-revalidate")
	}
	http.ServeContent(w, r, path, time.Time{}, bytes.NewReader(data))
}
