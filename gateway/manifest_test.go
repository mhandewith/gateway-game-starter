package gateway

import (
	"strings"
	"testing"
)

const validManifest = `{"schemaVersion":"1.0","id":"com.handewith.trivia","slug":"trivia","displayName":"Trivia","version":"1.0.0","basePath":"/apps/trivia","apiBasePath":"/api/apps/trivia/v1","healthUrl":"http://trivia:8080/health/ready","capabilities":{"lobby":true,"displayRole":true},"minimumGatewayContract":"1.0","access":{"default":"public","allowGuests":true}}`

func TestParseManifest(t *testing.T) {
	if m, err := ParseManifest([]byte(validManifest)); err != nil || m.Slug != "trivia" {
		t.Fatalf("manifest=%#v err=%v", m, err)
	}
	for _, bad := range []string{
		strings.Replace(validManifest, `"slug":"trivia"`, `"slug":"Bad Slug"`, 1),
		strings.Replace(validManifest, `"basePath":"/apps/trivia"`, `"basePath":"/apps/other"`, 1),
		strings.Replace(validManifest, `"schemaVersion":"1.0"`, `"schemaVersion":"2.0"`, 1),
		strings.Replace(validManifest, `"displayRole":true`, `"unknown":true`, 1),
		strings.Replace(validManifest, `,"displayRole":true`, ``, 1),
		strings.Replace(validManifest, `"allowGuests":true`, `"allowGuests":true,"gatewayPrivilege":"gateway.admin"`, 1),
	} {
		if _, err := ParseManifest([]byte(bad)); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
}
