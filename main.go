package main

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"
)

func main() {
	encoded := os.Getenv("GATEWAY_GAME_TOKEN_PUBLIC_KEY")
	publicKey, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(publicKey) != ed25519.PublicKeySize {
		log.Fatal("GATEWAY_GAME_TOKEN_PUBLIC_KEY must contain a base64 Ed25519 public key")
	}
	secureCookie, err := strconv.ParseBool(defaultValue(os.Getenv("GAME_COOKIE_SECURE"), "true"))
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

	game, err := newService(publicKey, serviceConfig{
		secureCookie: secureCookie,
		maxLobbies:   maxLobbies,
		maxSessions:  maxSessions,
		sessionTTL:   sessionTTL,
		lobbyIdleTTL: lobbyIdleTTL,
	})
	if err != nil {
		log.Fatal("configure game service")
	}
	server := &http.Server{
		Addr:              defaultValue(os.Getenv("HTTP_ADDR"), ":8087"),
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
	log.Printf("Gateway game starter listening on %s", server.Addr)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal("serve game")
	}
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
