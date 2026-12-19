package gateway

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

const gameTokenHeader = `{"alg":"EdDSA","typ":"GLT"}`
const defaultMaximumConsumedGameTokens = 100000

var (
	rawURL          = base64.RawURLEncoding
	assetKeyPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
)

type GameTokenClaims struct {
	Issuer      string            `json:"iss"`
	Subject     string            `json:"sub"`
	DisplayName string            `json:"displayName,omitempty"`
	Host        bool              `json:"host,omitempty"`
	Audience    string            `json:"aud"`
	LobbyID     string            `json:"lobby,omitempty"`
	Role        string            `json:"role,omitempty"`
	Assets      map[string]string `json:"assets,omitempty"`
	IssuedAt    int64             `json:"iat"`
	ExpiresAt   int64             `json:"exp"`
	TokenID     string            `json:"jti"`
}

type GameTokenIssuer struct {
	privateKey ed25519.PrivateKey
	lifetime   time.Duration
}

func NewGameTokenIssuer(privateKey ed25519.PrivateKey, lifetime time.Duration) (*GameTokenIssuer, error) {
	if len(privateKey) != ed25519.PrivateKeySize || lifetime <= 0 || lifetime > 5*time.Minute {
		return nil, errors.New("valid private key and token lifetime of at most five minutes required")
	}
	key := append(ed25519.PrivateKey(nil), privateKey...)
	return &GameTokenIssuer{key, lifetime}, nil
}

func (i *GameTokenIssuer) Issue(subject, audience string, now time.Time) (string, error) {
	return i.issue(GameTokenClaims{Subject: subject, Audience: audience}, now)
}

func (i *GameTokenIssuer) IssueLobby(subject, audience, lobbyID, role string, now time.Time) (string, error) {
	return i.IssueLobbyWithIdentity(subject, audience, lobbyID, role, "", false, now)
}

func (i *GameTokenIssuer) IssueLobbyWithIdentity(subject, audience, lobbyID, role, displayName string, host bool, now time.Time) (string, error) {
	return i.IssueLobbyWithIdentityAndAssets(subject, audience, lobbyID, role, displayName, host, nil, now)
}

func (i *GameTokenIssuer) IssueLobbyWithIdentityAndAssets(subject, audience, lobbyID, role, displayName string, host bool, assets map[string]string, now time.Time) (string, error) {
	if lobbyID == "" || (role != "player" && role != "display") {
		return "", errors.New("lobby and valid role required")
	}
	displayName = strings.TrimSpace(displayName)
	if len(displayName) > 40 {
		return "", errors.New("valid player name required")
	}
	for key, value := range assets {
		if !assetKeyPattern.MatchString(key) || len(key) > 32 {
			return "", errors.New("valid asset keys required")
		}
		if _, err := uuid.Parse(value); err != nil {
			return "", errors.New("valid asset identifiers required")
		}
	}
	if len(assets) > 8 {
		return "", errors.New("at most eight assets allowed")
	}
	return i.issue(GameTokenClaims{Subject: subject, DisplayName: displayName, Host: host, Audience: audience, LobbyID: lobbyID, Role: role, Assets: assets}, now)
}

func (i *GameTokenIssuer) issue(claims GameTokenClaims, now time.Time) (string, error) {
	subject, audience := claims.Subject, claims.Audience
	if subject == "" || audience == "" {
		return "", errors.New("subject and audience required")
	}
	claims.Issuer = "gatewaylobby"
	claims.IssuedAt = now.Unix()
	claims.ExpiresAt = now.Add(i.lifetime).Unix()
	claims.TokenID = uuid.NewString()
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	signed := rawURL.EncodeToString([]byte(gameTokenHeader)) + "." + rawURL.EncodeToString(payload)
	signature := ed25519.Sign(i.privateKey, []byte(signed))
	return signed + "." + rawURL.EncodeToString(signature), nil
}

type GameTokenVerifier struct {
	publicKey       ed25519.PublicKey
	audience        string
	maximumLifetime time.Duration
	maxConsumed     int
	mu              sync.Mutex
	consumed        map[string]int64
}

func NewGameTokenVerifier(publicKey ed25519.PublicKey, audience string, maximumLifetime time.Duration) (*GameTokenVerifier, error) {
	if len(publicKey) != ed25519.PublicKeySize || audience == "" || maximumLifetime <= 0 || maximumLifetime > 5*time.Minute {
		return nil, errors.New("valid public key, audience, and maximum lifetime required")
	}
	key := append(ed25519.PublicKey(nil), publicKey...)
	return &GameTokenVerifier{publicKey: key, audience: audience, maximumLifetime: maximumLifetime, maxConsumed: defaultMaximumConsumedGameTokens, consumed: map[string]int64{}}, nil
}

func (v *GameTokenVerifier) VerifyAndConsume(token string, now time.Time) (GameTokenClaims, error) {
	var claims GameTokenClaims
	if len(token) > 4096 {
		return claims, errors.New("invalid game token")
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return claims, errors.New("invalid game token")
	}
	header, err := rawURL.DecodeString(parts[0])
	if err != nil || rawURL.EncodeToString(header) != parts[0] || string(header) != gameTokenHeader {
		return claims, errors.New("invalid game token")
	}
	signature, err := rawURL.DecodeString(parts[2])
	if err != nil || rawURL.EncodeToString(signature) != parts[2] || !ed25519.Verify(v.publicKey, []byte(parts[0]+"."+parts[1]), signature) {
		return claims, errors.New("invalid game token")
	}
	payload, err := rawURL.DecodeString(parts[1])
	if err == nil && rawURL.EncodeToString(payload) != parts[1] {
		err = errors.New("noncanonical payload")
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	decodeErr := decoder.Decode(&claims)
	var extra any
	trailingErr := decoder.Decode(&extra)
	if err != nil || decodeErr != nil || trailingErr != io.EOF {
		return GameTokenClaims{}, errors.New("invalid game token")
	}
	nowUnix := now.Unix()
	if claims.Issuer != "gatewaylobby" || claims.Subject == "" || claims.Audience != v.audience || claims.TokenID == "" || claims.IssuedAt > nowUnix+30 || claims.ExpiresAt <= nowUnix || claims.ExpiresAt-claims.IssuedAt > int64(v.maximumLifetime/time.Second) || claims.ExpiresAt <= claims.IssuedAt {
		return GameTokenClaims{}, errors.New("invalid game token")
	}
	if (claims.LobbyID == "") != (claims.Role == "") || (claims.Role != "" && claims.Role != "player" && claims.Role != "display") {
		return GameTokenClaims{}, errors.New("invalid game token")
	}
	if len(claims.Assets) > 8 {
		return GameTokenClaims{}, errors.New("invalid game token")
	}
	for key, value := range claims.Assets {
		if !assetKeyPattern.MatchString(key) || len(key) > 32 {
			return GameTokenClaims{}, errors.New("invalid game token")
		}
		if _, err := uuid.Parse(value); err != nil {
			return GameTokenClaims{}, errors.New("invalid game token")
		}
	}
	if _, err := uuid.Parse(claims.TokenID); err != nil {
		return GameTokenClaims{}, errors.New("invalid game token")
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	for id, expiry := range v.consumed {
		if expiry <= nowUnix {
			delete(v.consumed, id)
		}
	}
	if _, exists := v.consumed[claims.TokenID]; exists {
		return GameTokenClaims{}, errors.New("game token replayed")
	}
	if len(v.consumed) >= v.maxConsumed {
		return GameTokenClaims{}, errors.New("game token replay capacity reached")
	}
	v.consumed[claims.TokenID] = claims.ExpiresAt
	return claims, nil
}
