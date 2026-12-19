package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/mhandewith/gateway-game-starter/gateway"
)

func testService(t *testing.T, secure bool) (*service, *gateway.GameTokenIssuer, time.Time) {
	t.Helper()
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	issuer, err := gateway.NewGameTokenIssuer(privateKey, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(2000000000, 0)
	service, err := newService(publicKey, serviceConfig{
		secureCookie: secure, maxLobbies: 10, maxSessions: 20,
		sessionTTL: time.Hour, lobbyIdleTTL: time.Hour,
	})
	if err != nil {
		t.Fatal(err)
	}
	service.now = func() time.Time { return now }
	return service, issuer, now
}

func exchange(t *testing.T, handler http.Handler, token string) (*http.Cookie, snapshot, int) {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, gameAPIBase+"/session", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	var state snapshot
	_ = json.Unmarshal(response.Body.Bytes(), &state)
	var cookie *http.Cookie
	if cookies := response.Result().Cookies(); len(cookies) > 0 {
		cookie = cookies[0]
	}
	return cookie, state, response.Code
}

func TestGatewayLaunchExchangeAndState(t *testing.T) {
	service, issuer, now := testService(t, false)
	token, err := issuer.IssueLobbyWithIdentityAndAssets(
		"account:owner", gameSlug, "lobby-one", "player", "Riley", true,
		map[string]string{"avatar": "71dc7b8d-389f-45ea-b1f7-47f9548c5313"}, now,
	)
	if err != nil {
		t.Fatal(err)
	}
	handler := service.handler()
	cookie, state, status := exchange(t, handler, token)
	if status != http.StatusCreated || cookie == nil || state.DisplayName != "Riley" || state.Role != "player" || !state.Host || state.Revision != 1 {
		t.Fatalf("status=%d cookie=%#v state=%#v", status, cookie, state)
	}
	if cookie.Name != "example_game_session" || !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode || cookie.Secure {
		t.Fatalf("development cookie=%#v", cookie)
	}
	if state.Assets["avatar"] != "/api/gateway/v1/lobbies/lobby-one/assets/avatar" {
		t.Fatalf("assets=%#v", state.Assets)
	}

	request := httptest.NewRequest(http.MethodGet, gameAPIBase+"/state", nil)
	request.AddCookie(cookie)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("state status=%d headers=%#v", response.Code, response.Header())
	}
	if _, _, replayStatus := exchange(t, handler, token); replayStatus != http.StatusUnauthorized {
		t.Fatalf("replay status=%d", replayStatus)
	}
}

func TestNonOwnerTokenOmitsHostAndSecureCookieIsHostOnly(t *testing.T) {
	service, issuer, now := testService(t, true)
	token, err := issuer.IssueLobbyWithIdentity("guest:player", gameSlug, "lobby-two", "display", "Screen", false, now)
	if err != nil {
		t.Fatal(err)
	}
	cookie, state, status := exchange(t, service.handler(), token)
	if status != http.StatusCreated || state.Host || state.Role != "display" {
		t.Fatalf("status=%d state=%#v", status, state)
	}
	if cookie == nil || cookie.Name != "__Host-example-game" || !cookie.Secure || !cookie.HttpOnly || cookie.Domain != "" || cookie.Path != "/" {
		t.Fatalf("production cookie=%#v", cookie)
	}
}

func TestRoutesUseGatewayPrefixes(t *testing.T) {
	service, _, _ := testService(t, false)
	handler := service.handler()
	for _, test := range []struct {
		path string
		want int
	}{
		{"/health/ready", http.StatusOK},
		{gameBase + "/", http.StatusOK},
		{"/", http.StatusNotFound},
		{"/api/gateway/v1/state", http.StatusNotFound},
	} {
		request := httptest.NewRequest(http.MethodGet, test.path, nil)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != test.want {
			t.Errorf("GET %s status=%d want=%d", test.path, response.Code, test.want)
		}
	}
}

func TestInvalidLaunchAndExpiredSessionAreRejected(t *testing.T) {
	service, issuer, now := testService(t, false)
	handler := service.handler()
	request := httptest.NewRequest(http.MethodPost, gameAPIBase+"/session", bytes.NewBuffer(nil))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("missing token status=%d", response.Code)
	}
	token, _ := issuer.IssueLobby("guest:one", gameSlug, "lobby-one", "player", now)
	cookie, _, _ := exchange(t, handler, token)
	service.now = func() time.Time { return now.Add(2 * time.Hour) }
	stateRequest := httptest.NewRequest(http.MethodGet, gameAPIBase+"/state", nil)
	stateRequest.AddCookie(cookie)
	stateResponse := httptest.NewRecorder()
	handler.ServeHTTP(stateResponse, stateRequest)
	if stateResponse.Code != http.StatusUnauthorized {
		t.Fatalf("expired session status=%d", stateResponse.Code)
	}
}

func TestManifestMatchesGatewayContract(t *testing.T) {
	data, err := os.ReadFile("manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := gateway.ParseManifest(data)
	if err != nil || manifest.Slug != gameSlug || !manifest.Capabilities.Lobby || !manifest.Access.AllowGuests {
		t.Fatalf("manifest=%#v err=%v", manifest, err)
	}
}

func TestConfigurationParsing(t *testing.T) {
	if value, err := positiveInt("25"); err != nil || value != 25 {
		t.Fatalf("integer value=%d err=%v", value, err)
	}
	if _, err := positiveInt("0"); err == nil {
		t.Fatal("zero capacity accepted")
	}
	if value, err := positiveDuration("90m"); err != nil || value != 90*time.Minute {
		t.Fatalf("duration value=%s err=%v", value, err)
	}
}
