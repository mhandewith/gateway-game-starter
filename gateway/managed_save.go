package gateway

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
)

const maxManagedSaveJSONBytes = 256 * 1024

var (
	ErrManagedSaveInvalid     = errors.New("invalid managed save request")
	ErrManagedSaveNotFound    = errors.New("managed save not found")
	ErrManagedSaveForbidden   = errors.New("managed save forbidden")
	ErrManagedSaveConflict    = errors.New("managed save revision conflict")
	ErrManagedSaveQuota       = errors.New("managed save quota reached")
	ErrManagedSaveRateLimited = errors.New("managed save rate limited")
	ErrManagedSaveUnavailable = errors.New("managed save unavailable")
)

type ManagedSave struct {
	Application   string          `json:"application"`
	Slot          string          `json:"slot"`
	FormatVersion int             `json:"formatVersion"`
	Revision      int64           `json:"revision"`
	Data          json.RawMessage `json:"data"`
	CreatedAt     time.Time       `json:"createdAt"`
	UpdatedAt     time.Time       `json:"updatedAt"`
}

type ManagedSaveClient struct {
	baseURL     string
	application string
	credential  string
	httpClient  *http.Client
}

// ConfigureManagedSaves enforces the shared deployment contract. Gateway mode
// requires protected saves; standalone mode must not access Gateway data.
func ConfigureManagedSaves(standalone bool, baseURL, application, credential string) (*ManagedSaveClient, error) {
	if standalone {
		if baseURL != "" || credential != "" {
			return nil, errors.New("managed saves are unavailable in standalone mode")
		}
		return nil, nil
	}
	if baseURL == "" || credential == "" {
		return nil, errors.New("Gateway mode requires GATEWAY_MANAGED_SAVE_BASE_URL and GATEWAY_MANAGED_SAVE_KEY")
	}
	return NewManagedSaveClient(baseURL, application, credential, nil)
}

func NewManagedSaveClient(baseURL, application, credential string, client *http.Client) (*ManagedSaveClient, error) {
	parsed, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, errors.New("managed save base URL must be an absolute HTTP or HTTPS URL")
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	decoded, err := hex.DecodeString(credential)
	if err != nil || len(decoded) != 32 || credential != strings.ToLower(credential) {
		return nil, errors.New("managed save credential must be 64 lowercase hexadecimal characters")
	}
	if !validManagedSaveName(application) {
		return nil, errors.New("valid managed save application required")
	}
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	return &ManagedSaveClient{
		baseURL: parsed.String(), application: application,
		credential: credential, httpClient: client,
	}, nil
}

// AccountIDFromSubject accepts hyphenated registered-account UUIDs regardless
// of hexadecimal letter casing and returns the canonical lowercase owner.
// Guest, standalone and malformed subjects can never own protected saves.
func AccountIDFromSubject(subject string) (string, bool) {
	raw, ok := strings.CutPrefix(subject, "account:")
	if !ok {
		return "", false
	}
	id, err := uuid.Parse(raw)
	if err != nil || id == uuid.Nil || !strings.EqualFold(raw, id.String()) {
		return "", false
	}
	return id.String(), true
}

func (c *ManagedSaveClient) Load(ctx context.Context, accountID, slot string) (ManagedSave, error) {
	if !validManagedSaveOwner(accountID) || !validManagedSaveName(slot) {
		return ManagedSave{}, ErrManagedSaveInvalid
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.endpoint(accountID, slot), nil)
	if err != nil {
		return ManagedSave{}, err
	}
	return c.do(request)
}

// Store creates when expectedRevision is nil and updates with compare-and-swap
// when it is non-nil. Data must be the complete authoritative next snapshot.
func (c *ManagedSaveClient) Store(ctx context.Context, accountID, slot string, formatVersion int, data json.RawMessage, expectedRevision *int64) (ManagedSave, error) {
	if !validManagedSaveOwner(accountID) || !validManagedSaveName(slot) || formatVersion < 1 || !validManagedSaveData(data) || (expectedRevision != nil && *expectedRevision < 1) {
		return ManagedSave{}, ErrManagedSaveInvalid
	}
	body := struct {
		FormatVersion    int             `json:"formatVersion"`
		Data             json.RawMessage `json:"data"`
		ExpectedRevision *int64          `json:"expectedRevision,omitempty"`
	}{formatVersion, data, expectedRevision}
	encoded, err := json.Marshal(body)
	if err != nil {
		return ManagedSave{}, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPut, c.endpoint(accountID, slot), bytes.NewReader(encoded))
	if err != nil {
		return ManagedSave{}, err
	}
	request.Header.Set("Content-Type", "application/json")
	return c.do(request)
}

func (c *ManagedSaveClient) endpoint(accountID, slot string) string {
	return strings.TrimRight(c.baseURL, "/") + "/api/gateway/v1/managed-game-saves/" +
		url.PathEscape(c.application) + "/" + url.PathEscape(accountID) + "/" + url.PathEscape(slot)
}

func (c *ManagedSaveClient) do(request *http.Request) (ManagedSave, error) {
	request.Header.Set("Authorization", "Bearer "+c.credential)
	request.Header.Set("Accept", "application/json")
	response, err := c.httpClient.Do(request)
	if err != nil {
		return ManagedSave{}, fmt.Errorf("%w: %v", ErrManagedSaveUnavailable, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
		return ManagedSave{}, managedSaveStatusError(response.StatusCode)
	}
	var save ManagedSave
	decoder := json.NewDecoder(io.LimitReader(response.Body, maxManagedSaveJSONBytes+4097))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&save); err != nil {
		return ManagedSave{}, fmt.Errorf("%w: invalid response", ErrManagedSaveUnavailable)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF || save.Application != c.application || !validManagedSaveName(save.Slot) || save.FormatVersion < 1 || save.Revision < 1 || !validManagedSaveData(save.Data) {
		return ManagedSave{}, fmt.Errorf("%w: invalid response", ErrManagedSaveUnavailable)
	}
	return save, nil
}

func managedSaveStatusError(status int) error {
	switch status {
	case http.StatusBadRequest:
		return ErrManagedSaveInvalid
	case http.StatusForbidden:
		return ErrManagedSaveForbidden
	case http.StatusNotFound:
		return ErrManagedSaveNotFound
	case http.StatusConflict:
		return ErrManagedSaveConflict
	case http.StatusUnprocessableEntity:
		return ErrManagedSaveQuota
	case http.StatusTooManyRequests:
		return ErrManagedSaveRateLimited
	default:
		return ErrManagedSaveUnavailable
	}
}

func validManagedSaveOwner(value string) bool {
	id, err := uuid.Parse(value)
	return err == nil && id != uuid.Nil && value == id.String()
}

func validManagedSaveName(value string) bool {
	return len(value) <= 64 && assetKeyPattern.MatchString(value)
}

func validManagedSaveData(data json.RawMessage) bool {
	trimmed := bytes.TrimSpace(data)
	return len(trimmed) > 1 && len(data) <= maxManagedSaveJSONBytes && json.Valid(data) &&
		(trimmed[0] == '{' || trimmed[0] == '[')
}
