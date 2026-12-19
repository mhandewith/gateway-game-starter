package gateway

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"regexp"
)

type Manifest struct {
	SchemaVersion string `json:"schemaVersion"`
	ID            string `json:"id"`
	Slug          string `json:"slug"`
	DisplayName   string `json:"displayName"`
	Version       string `json:"version"`
	BasePath      string `json:"basePath"`
	APIBasePath   string `json:"apiBasePath"`
	HealthURL     string `json:"healthUrl"`
	Capabilities  struct {
		Lobby       bool `json:"lobby"`
		DisplayRole bool `json:"displayRole"`
	} `json:"capabilities"`
	MinimumGatewayContract string `json:"minimumGatewayContract"`
	Access                 struct {
		Default     string `json:"default"`
		AllowGuests bool   `json:"allowGuests"`
	} `json:"access"`
}

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
var idPattern = regexp.MustCompile(`^[a-z0-9]+(?:[.-][a-z0-9]+)+$`)
var versionPattern = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-[0-9A-Za-z.-]+)?$`)

func ParseManifest(data []byte) (Manifest, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil || !hasKeys(raw, "schemaVersion", "id", "slug", "displayName", "version", "basePath", "apiBasePath", "healthUrl", "capabilities", "minimumGatewayContract", "access") {
		return Manifest{}, errors.New("invalid manifest")
	}
	for field, keys := range map[string][]string{"capabilities": {"lobby", "displayRole"}, "access": {"default", "allowGuests"}} {
		var nested map[string]json.RawMessage
		if json.Unmarshal(raw[field], &nested) != nil || !hasKeys(nested, keys...) {
			return Manifest{}, errors.New("invalid manifest")
		}
	}
	var m Manifest
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&m); err != nil {
		return m, errors.New("invalid manifest")
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		return m, errors.New("invalid manifest")
	}
	u, err := url.Parse(m.HealthURL)
	validAccess := m.Access.Default == "public" || m.Access.Default == "registered" || m.Access.Default == "closed"
	if m.SchemaVersion != "1.0" || !idPattern.MatchString(m.ID) || !slugPattern.MatchString(m.Slug) || len(m.DisplayName) < 1 || len(m.DisplayName) > 128 || !versionPattern.MatchString(m.Version) || m.BasePath != "/apps/"+m.Slug || m.APIBasePath != "/api/apps/"+m.Slug+"/v1" || err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || m.MinimumGatewayContract != "1.0" || !validAccess || (m.Access.AllowGuests && m.Access.Default != "public") {
		return Manifest{}, errors.New("invalid manifest")
	}
	return m, nil
}

func hasKeys(object map[string]json.RawMessage, keys ...string) bool {
	for _, key := range keys {
		if _, ok := object[key]; !ok {
			return false
		}
	}
	return true
}
