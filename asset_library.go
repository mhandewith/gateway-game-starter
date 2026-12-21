package main

import (
	"encoding/base64"

	"github.com/mhandewith/gateway-game-starter/gateway"
)

// Replace this placeholder with the game's committed or generated PNG asset
// library. Keep the same bytes available to standalone rendering and increment
// the version whenever a selected key or PNG changes.
const placeholderPlayerPNG = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="

func defaultAssetLibrary() (*gateway.AssetLibrary, error) {
	player, err := base64.StdEncoding.DecodeString(placeholderPlayerPNG)
	if err != nil {
		return nil, err
	}
	return gateway.NewAssetLibrary(gameSlug, 1, map[string][]byte{
		"player": player,
	})
}
