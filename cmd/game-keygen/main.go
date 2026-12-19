// Command game-keygen creates the Ed25519 key pair used for Gateway game launch tokens.
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"os"
)

func main() {
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		fmt.Fprintln(os.Stderr, "could not generate game launch key pair")
		os.Exit(1)
	}
	fmt.Printf("GATEWAY_GAME_TOKEN_PRIVATE_KEY=%s\n", base64.StdEncoding.EncodeToString(privateKey))
	fmt.Printf("GATEWAY_GAME_TOKEN_PUBLIC_KEY=%s\n", base64.StdEncoding.EncodeToString(publicKey))
}
