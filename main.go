package main

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"log"
	"net/http"
	"os"
	"os/signal"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/mhandewith/gateway-game-starter/gateway"
)

// buildVersion is injected by the container build workflow.
var buildVersion = "dev"

func main() {
	standalone, err := strconv.ParseBool(defaultValue(os.Getenv("GAME_STANDALONE"), "false"))
	if err != nil {
		log.Fatal("GAME_STANDALONE must be a boolean")
	}
	encoded := os.Getenv("GATEWAY_GAME_TOKEN_PUBLIC_KEY")
	var publicKey ed25519.PublicKey
	if encoded != "" {
		decoded, decodeErr := base64.StdEncoding.DecodeString(encoded)
		if decodeErr != nil || len(decoded) != ed25519.PublicKeySize {
			log.Fatal("GATEWAY_GAME_TOKEN_PUBLIC_KEY must contain a base64 Ed25519 public key")
		}
		publicKey = ed25519.PublicKey(decoded)
	}
	if !standalone && len(publicKey) != ed25519.PublicKeySize {
		log.Fatal("GATEWAY_GAME_TOKEN_PUBLIC_KEY must contain a base64 Ed25519 public key")
	}
	cookieDefault := "true"
	addressDefault := ":8087"
	if standalone {
		cookieDefault = "false"
		addressDefault = "127.0.0.1:8087"
	}
	secureCookie, err := strconv.ParseBool(defaultValue(os.Getenv("GAME_COOKIE_SECURE"), cookieDefault))
	if err != nil {
		log.Fatal("GAME_COOKIE_SECURE must be a boolean")
	}
	maxLobbies, err := positiveInt(defaultValue(os.Getenv("GAME_MAX_LOBBIES"), "1000"))
	if err != nil {
		log.Fatal("GAME_MAX_LOBBIES must be a positive integer")
	}
	maxSessions, err := positiveInt(defaultValue(os.Getenv("GAME_MAX_SESSIONS"), "5000"))
	if err != nil {
		log.Fatal("GAME_MAX_SESSIONS must be a positive integer")
	}
	sessionTTL, err := positiveDuration(defaultValue(os.Getenv("GAME_SESSION_TTL"), "12h"))
	if err != nil {
		log.Fatal("GAME_SESSION_TTL must be a positive duration")
	}
	lobbyIdleTTL, err := positiveDuration(defaultValue(os.Getenv("GAME_LOBBY_IDLE_TTL"), "1h"))
	if err != nil {
		log.Fatal("GAME_LOBBY_IDLE_TTL must be a positive duration")
	}
	managedSaves, err := gateway.ConfigureManagedSaves(
		standalone, os.Getenv("GATEWAY_MANAGED_SAVE_BASE_URL"), gameSlug, os.Getenv("GATEWAY_MANAGED_SAVE_KEY"),
	)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("managed saves configured=%t", managedSaves != nil)
	assetLibrary, err := defaultAssetLibrary()
	if err != nil {
		log.Fatal("invalid embedded asset library")
	}

	game, err := newService(publicKey, serviceConfig{
		standalone:   standalone,
		secureCookie: secureCookie,
		maxLobbies:   maxLobbies,
		maxSessions:  maxSessions,
		sessionTTL:   sessionTTL,
		lobbyIdleTTL: lobbyIdleTTL,
		managedSaves: managedSaves,
		assetLibrary: assetLibrary,
	})
	if err != nil {
		log.Fatal("configure game service")
	}
	server := &http.Server{
		Addr:              defaultValue(os.Getenv("HTTP_ADDR"), addressDefault),
		Handler:           game.handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	log.Printf("Gateway game starter listening on %s (standalone=%t build=%s)", server.Addr, standalone, buildRevision())
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal("serve game")
	}
}

func buildRevision() string {
	if revision := strings.TrimSpace(buildVersion); revision != "" && revision != "dev" {
		return revision
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, setting := range info.Settings {
			if setting.Key == "vcs.revision" && setting.Value != "" {
				revision := setting.Value
				if len(revision) > 12 {
					revision = revision[:12]
				}
				return revision
			}
		}
		if info.Main.Version != "" && info.Main.Version != "(devel)" {
			return info.Main.Version
		}
	}
	if strings.TrimSpace(buildVersion) == "" {
		return "unknown"
	}
	return buildVersion
}

func defaultValue(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func positiveInt(value string) (int, error) {
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 1 {
		return 0, strconv.ErrSyntax
	}
	return parsed, nil
}

func positiveDuration(value string) (time.Duration, error) {
	parsed, err := time.ParseDuration(value)
	if err != nil || parsed <= 0 {
		return 0, strconv.ErrSyntax
	}
	return parsed, nil
}
