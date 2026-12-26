package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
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
	assets, err := defaultAssetLibrary()
	if err != nil {
		t.Fatal(err)
	}
	saves, err := gateway.ConfigureManagedSaves(false, "https://gateway.example", gameSlug, strings.Repeat("ab", 32))
	if err != nil {
		t.Fatal(err)
	}
	service, err := newService(publicKey, serviceConfig{
		managedSaves: saves, secureCookie: secure, maxLobbies: 10, maxSessions: 20,
		sessionTTL: time.Hour, lobbyIdleTTL: time.Hour, assetLibrary: assets,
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
		"account:71dc7b8d-389f-45ea-b1f7-47f9548c5313", gameSlug, "lobby-one", "player", "Riley", true,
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
	if state.IdentityKind != "account" || !state.AccountBootstrap || state.SaveMode != "managed" {
		t.Fatalf("registered account classified incorrectly: %#v", state)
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
	var resumed snapshot
	if err := json.Unmarshal(response.Body.Bytes(), &resumed); err != nil || resumed.IdentityKind != "account" || !resumed.AccountBootstrap || resumed.SaveMode != "managed" {
		t.Fatalf("resumed account state=%#v err=%v", resumed, err)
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
	if state.IdentityKind != "guest" || state.AccountBootstrap || state.SaveMode != "spectator" {
		t.Fatalf("guest display classified incorrectly: %#v", state)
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
		{gateway.AssetSourcePath, http.StatusOK},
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

func TestStandaloneModeNeedsNoGatewayAndAssignsOneHost(t *testing.T) {
	assets, err := defaultAssetLibrary()
	if err != nil {
		t.Fatal(err)
	}
	service, err := newService(nil, serviceConfig{
		standalone: true, secureCookie: false, maxLobbies: 10, maxSessions: 20,
		sessionTTL: time.Hour, lobbyIdleTTL: time.Hour, assetLibrary: assets,
	})
	if err != nil {
		t.Fatal(err)
	}
	handler := service.handler()
	assetRequest := httptest.NewRequest(http.MethodGet, gateway.AssetSourcePath, nil)
	assetResponse := httptest.NewRecorder()
	handler.ServeHTTP(assetResponse, assetRequest)
	if assetResponse.Code != http.StatusOK {
		t.Fatalf("standalone asset source status=%d", assetResponse.Code)
	}
	rootRequest := httptest.NewRequest(http.MethodGet, "/", nil)
	rootResponse := httptest.NewRecorder()
	handler.ServeHTTP(rootResponse, rootRequest)
	if rootResponse.Code != http.StatusTemporaryRedirect || rootResponse.Header().Get("Location") != gameBase+"/" {
		t.Fatalf("root status=%d location=%q", rootResponse.Code, rootResponse.Header().Get("Location"))
	}

	displayRequest := httptest.NewRequest(http.MethodPost, gameAPIBase+"/standalone-session?role=display", nil)
	displayResponse := httptest.NewRecorder()
	handler.ServeHTTP(displayResponse, displayRequest)
	var display snapshot
	if err := json.Unmarshal(displayResponse.Body.Bytes(), &display); err != nil || displayResponse.Code != http.StatusCreated || display.Role != "display" || display.Host {
		t.Fatalf("display status=%d state=%#v err=%v", displayResponse.Code, display, err)
	}

	firstRequest := httptest.NewRequest(http.MethodPost, gameAPIBase+"/standalone-session", nil)
	firstResponse := httptest.NewRecorder()
	handler.ServeHTTP(firstResponse, firstRequest)
	var first snapshot
	if err := json.Unmarshal(firstResponse.Body.Bytes(), &first); err != nil || firstResponse.Code != http.StatusCreated || !first.Host || first.Role != "player" {
		t.Fatalf("first status=%d state=%#v err=%v", firstResponse.Code, first, err)
	}

	secondRequest := httptest.NewRequest(http.MethodPost, gameAPIBase+"/standalone-session", nil)
	secondResponse := httptest.NewRecorder()
	handler.ServeHTTP(secondResponse, secondRequest)
	if first.IdentityKind != "standalone" || first.AccountBootstrap || first.SaveMode != "standalone" {
		t.Fatalf("standalone player classified incorrectly: %#v", first)
	}
	var second snapshot
	if err := json.Unmarshal(secondResponse.Body.Bytes(), &second); err != nil || secondResponse.Code != http.StatusCreated || second.Host {
		t.Fatalf("second status=%d state=%#v err=%v", secondResponse.Code, second, err)
	}
}

func TestStandaloneEndpointIsAbsentInGatewayMode(t *testing.T) {
	service, _, _ := testService(t, false)
	request := httptest.NewRequest(http.MethodPost, gameAPIBase+"/standalone-session", nil)
	response := httptest.NewRecorder()
	service.handler().ServeHTTP(response, request)
	if response.Code != http.StatusNotFound {
		t.Fatalf("standalone endpoint status=%d", response.Code)
	}
	if _, err := newService(nil, serviceConfig{
		maxLobbies: 1, maxSessions: 1, sessionTTL: time.Hour, lobbyIdleTTL: time.Hour, assetLibrary: mustAssetLibrary(t),
	}); err == nil {
		t.Fatal("Gateway mode accepted a missing public key")
	}
}

func mustAssetLibrary(t *testing.T) *gateway.AssetLibrary {
	t.Helper()
	library, err := defaultAssetLibrary()
	if err != nil {
		t.Fatal(err)
	}
	return library
}

func TestGatewayAssetSource(t *testing.T) {
	service, _, _ := testService(t, false)
	request := httptest.NewRequest(http.MethodGet, gateway.AssetSourcePath, nil)
	response := httptest.NewRecorder()
	service.handler().ServeHTTP(response, request)
	var source struct {
		SchemaVersion int    `json:"schemaVersion"`
		Application   string `json:"application"`
		AssetBundle   struct {
			Version int64             `json:"version"`
			Images  map[string][]byte `json:"images"`
		} `json:"assetBundle"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &source); err != nil {
		t.Fatal(err)
	}
	if response.Code != http.StatusOK || response.Header().Get("Content-Type") != "application/json; charset=utf-8" || source.SchemaVersion != 1 || source.Application != gameSlug || source.AssetBundle.Version != 1 || len(source.AssetBundle.Images) != 1 {
		t.Fatalf("status=%d headers=%#v source=%#v", response.Code, response.Header(), source)
	}
	if _, err := png.Decode(bytes.NewReader(source.AssetBundle.Images["player"])); err != nil {
		t.Fatalf("player asset is not a PNG: %v", err)
	}

	request = httptest.NewRequest(http.MethodPost, gateway.AssetSourcePath, nil)
	response = httptest.NewRecorder()
	service.handler().ServeHTTP(response, request)
	if response.Code != http.StatusMethodNotAllowed || !strings.Contains(response.Header().Get("Allow"), http.MethodGet) {
		t.Fatalf("POST status=%d allow=%q", response.Code, response.Header().Get("Allow"))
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

func TestGatewayIdentityKinds(t *testing.T) {
	service, issuer, now := testService(t, false)
	handler := service.handler()
	const account = "account:71dc7b8d-389f-45ea-b1f7-47f9548c5313"
	for _, tc := range []struct {
		subject   string
		role      string
		kind      string
		saveMode  string
		bootstrap bool
		status    int
	}{
		{account, "player", "account", "managed", true, http.StatusCreated},
		{"account:" + strings.ToUpper(strings.TrimPrefix(account, "account:")), "player", "account", "managed", true, http.StatusCreated},
		{"account:71DC7b8d-389F-45ea-B1f7-47f9548c5313", "player", "account", "managed", true, http.StatusCreated},
		{account, "display", "account", "spectator", false, http.StatusCreated},
		{"guest-profile:71dc7b8d-389f-45ea-b1f7-47f9548c5313", "player", "guest", "guest", false, http.StatusCreated},
		{"guest:legacy", "player", "guest", "guest", false, http.StatusCreated},
		{"account:invalid", "player", "", "", false, http.StatusUnauthorized},
		{"standalone:forged", "player", "", "", false, http.StatusUnauthorized},
		{"unknown:identity", "player", "", "", false, http.StatusUnauthorized},
	} {
		t.Run(tc.subject+"/"+tc.role, func(t *testing.T) {
			token, err := issuer.IssueLobbyWithIdentity(tc.subject, gameSlug, "lobby-account", tc.role, "Same name", false, now)
			if err != nil {
				t.Fatal(err)
			}
			cookie, state, status := exchange(t, handler, token)
			if status != tc.status || state.IdentityKind != tc.kind || state.SaveMode != tc.saveMode || state.AccountBootstrap != tc.bootstrap {
				t.Fatalf("status=%d snapshot=%#v", status, state)
			}
			if status == http.StatusUnauthorized {
				if cookie != nil {
					t.Fatal("invalid subject received a session")
				}
				return
			}
			request := httptest.NewRequest(http.MethodGet, gameAPIBase+"/state", nil)
			request.AddCookie(cookie)
			principal, _, ok := service.current(request)
			if !ok {
				t.Fatal("could not authenticate game cookie")
			}
			if tc.kind == "account" && principal.subject != account {
				t.Fatal("verified account subject was not normalized")
			}
			owner, canSave := principal.accountOwner()
			if canSave != tc.bootstrap || (canSave && owner != strings.TrimPrefix(account, "account:")) || (!canSave && owner != "") {
				t.Fatal("protected-save owner incorrectly authorized")
			}
		})
	}
}

func TestGatewayServiceRequiresManagedSaves(t *testing.T) {
	publicKey, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	config := serviceConfig{
		maxLobbies: 1, maxSessions: 1, sessionTTL: time.Hour, lobbyIdleTTL: time.Hour,
		assetLibrary: mustAssetLibrary(t),
	}
	if _, err := newService(publicKey, config); err == nil || !strings.Contains(err.Error(), "managed saves required") {
		t.Fatalf("Gateway mode must reject a missing managed-save client, got %v", err)
	}
}

func TestDeleteGameSession(t *testing.T) {
	service, issuer, now := testService(t, true)
	token, err := issuer.IssueLobbyWithIdentity("guest:player", gameSlug, "lobby-one", "player", "Riley", false, now)
	if err != nil {
		t.Fatal(err)
	}
	handler := service.handler()
	cookie, _, status := exchange(t, handler, token)
	if status != http.StatusCreated || cookie == nil {
		t.Fatalf("exchange status=%d", status)
	}
	request := httptest.NewRequest(http.MethodDelete, "https://games.example"+gameAPIBase+"/session", nil)
	request.AddCookie(cookie)
	request.Header.Set("Origin", "https://other.example")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("cross-origin delete status=%d", response.Code)
	}
	request.Header.Set("Origin", "https://games.example")
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("delete status=%d", response.Code)
	}
	cookies := response.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != cookie.Name || cookies[0].MaxAge >= 0 || !cookies[0].Secure || !cookies[0].HttpOnly {
		t.Fatalf("expired cookie=%#v", cookies)
	}
	state := httptest.NewRequest(http.MethodGet, gameAPIBase+"/state", nil)
	state.AddCookie(cookie)
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, state)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("revoked session status=%d", response.Code)
	}
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("repeated delete status=%d", response.Code)
	}
}
