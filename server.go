package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mhandewith/gateway-game-starter/gateway"
)

const (
	gameSlug    = "example-game"
	gameBase    = "/apps/" + gameSlug
	gameAPIBase = "/api/apps/" + gameSlug + "/v1"
)

//go:embed web/*
var webFiles embed.FS

type identity struct {
	subject     string
	displayName string
	lobbyID     string
	role        string
	host        bool
	assets      map[string]string
	standalone  bool
	expires     time.Time
}

type lobbyEntry struct {
	revision     uint64
	lastActivity time.Time
}

type serviceConfig struct {
	standalone   bool
	secureCookie bool
	maxLobbies   int
	maxSessions  int
	sessionTTL   time.Duration
	lobbyIdleTTL time.Duration
	managedSaves *gateway.ManagedSaveClient
	assetLibrary *gateway.AssetLibrary
}

type service struct {
	mu           sync.Mutex
	verifier     *gateway.GameTokenVerifier
	now          func() time.Time
	standalone   bool
	localNext    int
	localHost    bool
	secureCookie bool
	maxLobbies   int
	maxSessions  int
	sessionTTL   time.Duration
	lobbyIdleTTL time.Duration
	lobbies      map[string]*lobbyEntry
	sessions     map[string]identity
	managedSaves *gateway.ManagedSaveClient
	assetLibrary *gateway.AssetLibrary
	web          *gateway.VersionedWeb
}

type snapshot struct {
	Revision         uint64            `json:"revision"`
	DisplayName      string            `json:"displayName"`
	Role             string            `json:"role"`
	Host             bool              `json:"host"`
	IdentityKind     string            `json:"identityKind"`
	AccountBootstrap bool              `json:"accountBootstrap"`
	SaveMode         string            `json:"saveMode"`
	Message          string            `json:"message"`
	Assets           map[string]string `json:"assets,omitempty"`
}

func newService(publicKey ed25519.PublicKey, config serviceConfig) (*service, error) {
	if config.maxLobbies < 1 || config.maxSessions < 1 || config.sessionTTL <= 0 || config.lobbyIdleTTL <= 0 {
		return nil, errors.New("positive lobby, session, and lifetime limits required")
	}
	var verifier *gateway.GameTokenVerifier
	if len(publicKey) == ed25519.PublicKeySize {
		var err error
		verifier, err = gateway.NewGameTokenVerifier(publicKey, gameSlug, 5*time.Minute)
		if err != nil {
			return nil, err
		}
	} else if !config.standalone {
		return nil, errors.New("Gateway public key required outside standalone mode")
	}
	if config.standalone && config.managedSaves != nil {
		return nil, errors.New("managed saves are unavailable in standalone mode")
	}
	if !config.standalone && config.managedSaves == nil {
		return nil, errors.New("managed saves required in Gateway mode")
	}
	if config.assetLibrary == nil {
		return nil, errors.New("asset library required")
	}
	root, err := fs.Sub(webFiles, "web")
	if err != nil {
		return nil, err
	}
	web, err := gateway.NewVersionedWeb(root, webFiles, buildRevision())
	if err != nil {
		return nil, err
	}
	return &service{
		verifier: verifier, now: time.Now, standalone: config.standalone, secureCookie: config.secureCookie,
		maxLobbies: config.maxLobbies, maxSessions: config.maxSessions,
		sessionTTL: config.sessionTTL, lobbyIdleTTL: config.lobbyIdleTTL,
		lobbies: map[string]*lobbyEntry{}, sessions: map[string]identity{},
		managedSaves: config.managedSaves,
		assetLibrary: config.assetLibrary,
		web:          web,
	}, nil
}

func (s *service) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health/ready", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ready\n"))
	})
	mux.Handle("GET "+gateway.AssetSourcePath, s.assetLibrary)
	mux.HandleFunc("GET "+gameAPIBase+"/version", s.web.Version)
	mux.HandleFunc("POST "+gameAPIBase+"/session", s.handshake)
	mux.HandleFunc("DELETE "+gameAPIBase+"/session", s.deleteSession)
	if s.standalone {
		mux.HandleFunc("POST "+gameAPIBase+"/standalone-session", s.standaloneSession)
		mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/" {
				http.NotFound(w, r)
				return
			}
			http.Redirect(w, r, gameBase+"/", http.StatusTemporaryRedirect)
		})
	}
	mux.HandleFunc("GET "+gameAPIBase+"/state", s.state)
	mux.Handle("GET "+gameBase+"/", http.StripPrefix(gameBase+"/", s.web))
	return mux
}

func (s *service) handshake(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	fields := strings.Fields(r.Header.Get("Authorization"))
	if len(fields) != 2 || fields[0] != "Bearer" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if s.verifier == nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	claims, err := s.verifier.VerifyAndConsume(fields[1], s.now())
	if err != nil || claims.LobbyID == "" || (claims.Role != "player" && claims.Role != "display") {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	// A signed but malformed account subject is never a guest.
	if s.standalone || gatewayIdentityKind(claims.Subject) == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	// Normalize verified account UUIDs before storing the game session so
	// different hexadecimal letter casing never creates a separate identity.
	if accountID, ok := gateway.AccountIDFromSubject(claims.Subject); ok {
		claims.Subject = "account:" + accountID
	}
	s.establishSession(w, identity{
		subject: claims.Subject, displayName: claims.DisplayName, lobbyID: claims.LobbyID,
		role: claims.Role, host: claims.Host, assets: assetURLs(claims.LobbyID, claims.Assets),
	})
}

func (s *service) standaloneSession(w http.ResponseWriter, r *http.Request) {
	role := r.URL.Query().Get("role")
	if role == "" {
		role = "player"
	}
	if role != "player" && role != "display" {
		http.Error(w, "invalid standalone role", http.StatusBadRequest)
		return
	}
	subjectToken, err := randomSessionToken()
	if err != nil {
		http.Error(w, "service unavailable", http.StatusServiceUnavailable)
		return
	}
	s.mu.Lock()
	s.cleanupLocked(s.now())
	if s.lobbies["standalone"] == nil {
		s.localNext = 0
		s.localHost = false
	}
	s.localNext++
	number := s.localNext
	host := role == "player" && !s.localHost
	if host {
		s.localHost = true
	}
	s.mu.Unlock()
	label := "Local Player"
	if role == "display" {
		label = "Local Display"
	}
	s.establishSession(w, identity{
		subject: "standalone:" + subjectToken, displayName: label + " " + strconv.Itoa(number),
		lobbyID: "standalone", role: role, host: host, standalone: true,
	})
}

func (s *service) establishSession(w http.ResponseWriter, principal identity) {
	sessionToken, err := randomSessionToken()
	if err != nil {
		http.Error(w, "service unavailable", http.StatusServiceUnavailable)
		return
	}
	now := s.now()
	s.mu.Lock()
	s.cleanupLocked(now)
	if len(s.sessions) >= s.maxSessions {
		s.mu.Unlock()
		http.Error(w, "service unavailable", http.StatusServiceUnavailable)
		return
	}
	lobby := s.lobbies[principal.lobbyID]
	if lobby == nil {
		if len(s.lobbies) >= s.maxLobbies {
			s.mu.Unlock()
			http.Error(w, "service unavailable", http.StatusServiceUnavailable)
			return
		}
		lobby = &lobbyEntry{revision: 1, lastActivity: now}
		s.lobbies[principal.lobbyID] = lobby
	}
	lobby.lastActivity = now
	expires := now.Add(s.sessionTTL)
	principal.expires = expires
	s.sessions[sessionToken] = principal
	response := snapshotFor(principal, lobby.revision)
	s.mu.Unlock()

	http.SetCookie(w, &http.Cookie{
		Name: s.cookieName(), Value: sessionToken, Path: "/", Expires: expires,
		Secure: s.secureCookie, HttpOnly: true, SameSite: http.SameSiteStrictMode,
	})
	writeJSON(w, http.StatusCreated, response)
}

func (s *service) deleteSession(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) {
		http.Error(w, "cross-origin request", http.StatusForbidden)
		return
	}
	if cookie, err := r.Cookie(s.cookieName()); err == nil {
		s.mu.Lock()
		delete(s.sessions, cookie.Value)
		s.mu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{
		Name: s.cookieName(), Value: "", Path: "/", MaxAge: -1, Expires: time.Unix(0, 0),
		Secure: s.secureCookie, HttpOnly: true, SameSite: http.SameSiteStrictMode,
	})
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

func sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	parsed, err := url.Parse(origin)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return false
	}
	return strings.EqualFold(parsed.Host, r.Host)
}

func (s *service) state(w http.ResponseWriter, r *http.Request) {
	principal, revision, ok := s.current(r)
	if !ok {
		w.Header().Set("Cache-Control", "no-store")
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	writeJSON(w, http.StatusOK, snapshotFor(principal, revision))
}

func (s *service) current(r *http.Request) (identity, uint64, bool) {
	cookie, err := r.Cookie(s.cookieName())
	if err != nil {
		return identity{}, 0, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	s.cleanupLocked(now)
	principal, ok := s.sessions[cookie.Value]
	if !ok {
		return identity{}, 0, false
	}
	lobby := s.lobbies[principal.lobbyID]
	if lobby == nil {
		return identity{}, 0, false
	}
	lobby.lastActivity = now
	return principal, lobby.revision, true
}

func (s *service) cleanupLocked(now time.Time) {
	active := make(map[string]bool, len(s.sessions))
	for token, session := range s.sessions {
		if !now.Before(session.expires) {
			delete(s.sessions, token)
			continue
		}
		active[session.lobbyID] = true
	}
	for lobbyID, lobby := range s.lobbies {
		if !active[lobbyID] && !now.Before(lobby.lastActivity.Add(s.lobbyIdleTTL)) {
			delete(s.lobbies, lobbyID)
		}
	}
}

func (s *service) cookieName() string {
	if s.secureCookie {
		return "__Host-example-game"
	}
	return "example_game_session"
}

// gatewayIdentityKind classifies only verified launch-token subjects. The
// browser's display name, avatar and optional account metadata are not identity.
func gatewayIdentityKind(subject string) string {
	if _, ok := gateway.AccountIDFromSubject(subject); ok {
		return "account"
	}
	for _, prefix := range []string{"guest-profile:", "guest:"} {
		if value, ok := strings.CutPrefix(subject, prefix); ok && value != "" {
			return "guest"
		}
	}
	return ""
}

// accountOwner is the only source of a protected-save owner for a player.
// Call this after authenticating the game cookie; never accept an owner from
// browser JSON. An unavailable save must not change the verified identity.
func (principal identity) accountOwner() (string, bool) {
	if principal.standalone || principal.role != "player" {
		return "", false
	}
	return gateway.AccountIDFromSubject(principal.subject)
}

func snapshotFor(principal identity, revision uint64) snapshot {
	message := "Gateway launch accepted. Replace this state with your authoritative game model."
	kind := gatewayIdentityKind(principal.subject)
	if principal.standalone {
		kind = "standalone"
		message = "Standalone session ready. Replace this state with your authoritative game model."
	}
	_, accountPlayer := principal.accountOwner()
	// This is a capability/status hint, not a receipt for saved progress.
	// Gameplay must distinguish successful writes from load/write failures.
	saveMode := "unavailable"
	switch {
	case principal.role == "display":
		saveMode = "spectator"
	case principal.standalone:
		saveMode = "standalone"
	case accountPlayer:
		saveMode = "managed"
	case kind == "guest":
		saveMode = "guest"
	}
	return snapshot{
		Revision: revision, DisplayName: principal.displayName, Role: principal.role,
		Host: principal.host, IdentityKind: kind, AccountBootstrap: accountPlayer,
		SaveMode: saveMode, Message: message, Assets: principal.assets,
	}
}

func assetURLs(lobbyID string, assets map[string]string) map[string]string {
	if len(assets) == 0 {
		return nil
	}
	result := make(map[string]string, len(assets))
	for kind := range assets {
		result[kind] = "/api/gateway/v1/lobbies/" + url.PathEscape(lobbyID) + "/assets/" + url.PathEscape(kind)
	}
	return result
}

func randomSessionToken() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
