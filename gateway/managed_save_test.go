package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const testAccountID = "9f77d318-2f49-42eb-b38d-bcdd1ca83e94"
const testManagedKey = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func TestAccountIDFromSubject(t *testing.T) {
	for _, raw := range []string{testAccountID, strings.ToUpper(testAccountID), "9F77d318-2F49-42eb-B38d-bcdd1ca83e94"} {
		if got, ok := AccountIDFromSubject("account:" + raw); !ok || got != testAccountID {
			t.Fatalf("account subject = %q, %t", got, ok)
		}
	}
	for _, subject := range []string{
		"guest:browser", "standalone:one", testAccountID,
		"account:00000000-0000-0000-0000-000000000000", "account:BAD",
		"account:" + strings.ReplaceAll(testAccountID, "-", ""),
		"account:{" + testAccountID + "}", "account:urn:uuid:" + testAccountID,
		"account: " + testAccountID,
	} {
		if _, ok := AccountIDFromSubject(subject); ok {
			t.Fatalf("accepted %q", subject)
		}
	}
}

func TestManagedSaveLoadAndStore(t *testing.T) {
	revision := int64(7)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/gateway/v1/managed-game-saves/example-game/"+testAccountID+"/progress" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer "+testManagedKey {
			t.Error("missing backend credential")
		}
		if r.Method == http.MethodPut {
			body, _ := io.ReadAll(r.Body)
			var request struct {
				FormatVersion    int             `json:"formatVersion"`
				Data             json.RawMessage `json:"data"`
				ExpectedRevision *int64          `json:"expectedRevision"`
			}
			if json.Unmarshal(body, &request) != nil || request.FormatVersion != 2 || request.ExpectedRevision == nil || *request.ExpectedRevision != revision || !strings.Contains(string(request.Data), `"gold":25`) {
				t.Errorf("request = %s", body)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"application":"example-game","slot":"progress","formatVersion":2,"revision":8,"data":{"gold":25},"createdAt":"2030-01-02T03:04:05Z","updatedAt":"2030-01-02T03:05:05Z"}`)
	}))
	defer server.Close()
	client, err := NewManagedSaveClient(server.URL, "example-game", testManagedKey, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := client.Load(context.Background(), testAccountID, "progress")
	if err != nil || loaded.Revision != 8 {
		t.Fatalf("load = %#v, %v", loaded, err)
	}
	saved, err := client.Store(context.Background(), testAccountID, "progress", 2, json.RawMessage(`{"gold":25}`), &revision)
	if err != nil || saved.Revision != 8 {
		t.Fatalf("store = %#v, %v", saved, err)
	}
}

func TestManagedSaveStatusErrors(t *testing.T) {
	for status, expected := range map[int]error{
		http.StatusBadRequest:          ErrManagedSaveInvalid,
		http.StatusForbidden:           ErrManagedSaveForbidden,
		http.StatusNotFound:            ErrManagedSaveNotFound,
		http.StatusConflict:            ErrManagedSaveConflict,
		http.StatusUnprocessableEntity: ErrManagedSaveQuota,
		http.StatusTooManyRequests:     ErrManagedSaveRateLimited,
		http.StatusServiceUnavailable:  ErrManagedSaveUnavailable,
	} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "no", status) }))
			defer server.Close()
			client, _ := NewManagedSaveClient(server.URL, "example-game", testManagedKey, server.Client())
			_, err := client.Load(context.Background(), testAccountID, "progress")
			if !errors.Is(err, expected) {
				t.Fatalf("error = %v, want %v", err, expected)
			}
		})
	}
}

func TestManagedSaveValidation(t *testing.T) {
	for _, test := range []struct {
		base, app, key string
	}{
		{"not-a-url", "example-game", testManagedKey},
		{"https://gateway.example", "Bad_App", testManagedKey},
		{"https://gateway.example", "example-game", "short"},
		{"https://gateway.example", "example-game", strings.ToUpper(testManagedKey)},
	} {
		if _, err := NewManagedSaveClient(test.base, test.app, test.key, nil); err == nil {
			t.Fatalf("accepted %#v", test)
		}
	}
	client, _ := NewManagedSaveClient("https://gateway.example", "example-game", testManagedKey, nil)
	if _, err := client.Load(context.Background(), "guest:one", "progress"); !errors.Is(err, ErrManagedSaveInvalid) {
		t.Fatalf("invalid owner error = %v", err)
	}
	if _, err := client.Store(context.Background(), testAccountID, "progress", 1, json.RawMessage(`null`), nil); !errors.Is(err, ErrManagedSaveInvalid) {
		t.Fatalf("invalid data error = %v", err)
	}
}

func TestConfigureManagedSaves(t *testing.T) {
	for _, tc := range []struct {
		name       string
		standalone bool
		baseURL    string
		key        string
		wantClient bool
		wantErr    bool
	}{
		{"standalone", true, "", "", false, false},
		{"standalone_with_saves", true, "https://gateway.example", testManagedKey, false, true},
		{"standalone_with_key", true, "", testManagedKey, false, true},
		{"gateway_missing_both", false, "", "", false, true},
		{"gateway_missing_key", false, "https://gateway.example", "", false, true},
		{"gateway_missing_url", false, "", testManagedKey, false, true},
		{"gateway_invalid_url", false, "invalid", testManagedKey, false, true},
		{"gateway_invalid_key", false, "https://gateway.example", "invalid", false, true},
		{"gateway_configured", false, "https://gateway.example", testManagedKey, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, err := ConfigureManagedSaves(tc.standalone, tc.baseURL, "example-game", tc.key)
			if (err != nil) != tc.wantErr || (client != nil) != tc.wantClient {
				t.Fatalf("configured=%t err=%v", client != nil, err)
			}
		})
	}
}
