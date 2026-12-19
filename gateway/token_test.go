package gateway

import (
	"crypto/ed25519"
	"crypto/rand"
	"strings"
	"testing"
	"time"
)

func TestGameTokenAudienceExpiryTamperAndReplay(t *testing.T) {
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	issuer, _ := NewGameTokenIssuer(privateKey, time.Minute)
	now := time.Unix(2000000000, 0)
	token, err := issuer.Issue("account:123", "trivia", now)
	if err != nil {
		t.Fatal(err)
	}
	verifier, _ := NewGameTokenVerifier(publicKey, "trivia", time.Minute)
	claims, err := verifier.VerifyAndConsume(token, now)
	if err != nil || claims.Subject != "account:123" {
		t.Fatalf("claims=%#v err=%v", claims, err)
	}
	if _, err := verifier.VerifyAndConsume(token, now); err == nil {
		t.Fatal("replay accepted")
	}
	wrongAudience, _ := NewGameTokenVerifier(publicKey, "chess", time.Minute)
	if _, err := wrongAudience.VerifyAndConsume(token, now); err == nil {
		t.Fatal("wrong audience accepted")
	}
	expired, _ := NewGameTokenVerifier(publicKey, "trivia", time.Minute)
	if _, err := expired.VerifyAndConsume(token, now.Add(2*time.Minute)); err == nil {
		t.Fatal("expired token accepted")
	}
	tampered := token[:len(token)-1] + map[bool]string{true: "A", false: "B"}[strings.HasSuffix(token, "B")]
	fresh, _ := NewGameTokenVerifier(publicKey, "trivia", time.Minute)
	if _, err := fresh.VerifyAndConsume(tampered, now); err == nil {
		t.Fatal("tampered token accepted")
	}
}

func TestLobbyGameTokenCarriesSignedLobbyAndRole(t *testing.T) {
	publicKey, privateKey, _ := ed25519.GenerateKey(rand.Reader)
	issuer, _ := NewGameTokenIssuer(privateKey, time.Minute)
	now := time.Unix(2000000000, 0)
	token, err := issuer.IssueLobby("guest:123", "tic-tac-toe", "lobby-123", "display", now)
	if err != nil {
		t.Fatal(err)
	}
	verifier, _ := NewGameTokenVerifier(publicKey, "tic-tac-toe", time.Minute)
	claims, err := verifier.VerifyAndConsume(token, now)
	if err != nil || claims.Subject != "guest:123" || claims.LobbyID != "lobby-123" || claims.Role != "display" {
		t.Fatalf("claims=%#v err=%v", claims, err)
	}
	for _, role := range []string{"", "owner", "Player"} {
		if _, err := issuer.IssueLobby("guest:123", "tic-tac-toe", "lobby-123", role, now); err == nil {
			t.Fatalf("role %q accepted", role)
		}
	}
}

func TestLobbyGameTokenCarriesSignedPlayerName(t *testing.T) {
	publicKey, privateKey, _ := ed25519.GenerateKey(rand.Reader)
	issuer, _ := NewGameTokenIssuer(privateKey, time.Minute)
	now := time.Unix(2000000000, 0)
	token, err := issuer.IssueLobbyWithIdentity("guest:123", "tic-tac-toe", "lobby-123", "player", "  Riley  ", true, now)
	if err != nil {
		t.Fatal(err)
	}
	verifier, _ := NewGameTokenVerifier(publicKey, "tic-tac-toe", time.Minute)
	claims, err := verifier.VerifyAndConsume(token, now)
	if err != nil || claims.DisplayName != "Riley" || !claims.Host {
		t.Fatalf("claims=%#v err=%v", claims, err)
	}
	if _, err := issuer.IssueLobbyWithIdentity("guest:123", "tic-tac-toe", "lobby-123", "player", strings.Repeat("x", 41), false, now); err == nil {
		t.Fatal("oversized player name accepted")
	}
}

func TestGameTokenReplayCacheIsBoundedAndReclaimsExpiry(t *testing.T) {
	publicKey, privateKey, _ := ed25519.GenerateKey(rand.Reader)
	issuer, _ := NewGameTokenIssuer(privateKey, time.Minute)
	verifier, _ := NewGameTokenVerifier(publicKey, "tic-tac-toe", time.Minute)
	verifier.maxConsumed = 1
	now := time.Unix(2000000000, 0)
	first, _ := issuer.IssueLobby("guest:first", "tic-tac-toe", "lobby-one", "player", now)
	second, _ := issuer.IssueLobby("guest:second", "tic-tac-toe", "lobby-two", "player", now)
	if _, err := verifier.VerifyAndConsume(first, now); err != nil {
		t.Fatal(err)
	}
	if _, err := verifier.VerifyAndConsume(second, now); err == nil {
		t.Fatal("replay cache accepted a token beyond its capacity")
	}
	later := now.Add(2 * time.Minute)
	third, _ := issuer.IssueLobby("guest:third", "tic-tac-toe", "lobby-three", "player", later)
	if _, err := verifier.VerifyAndConsume(third, later); err != nil {
		t.Fatalf("expired replay entry did not release capacity: %v", err)
	}
}
