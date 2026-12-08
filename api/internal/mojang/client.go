// Package mojang resolves Minecraft Java Edition usernames to UUIDs via Mojang's public API.
package mojang

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/KayraBulbul/Overworld-Atlas/api/internal/auth"
	"github.com/jackc/pgx/v5/pgtype"
)

var (
	ErrInvalidUsername = errors.New("invalid minecraft username")
	ErrNotFound        = errors.New("minecraft profile not found")
	ErrUnavailable     = errors.New("mojang profile service unavailable")

	validUsernameRe = regexp.MustCompile(`^[A-Za-z0-9_]{3,16}$`)
)

// Profile represents a resolved Minecraft Java Edition player identity.
type Profile struct {
	ID   pgtype.UUID
	Name string
}

// Client queries Mojang's username-to-UUID lookup endpoint.
type Client struct {
	baseURL    string
	httpClient *http.Client
}

func NewClient(baseURL string) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		httpClient: &http.Client{
			Timeout: 5 * time.Second,
		},
	}
}

func ValidateUsername(username string) bool {
	return validUsernameRe.MatchString(username)
}

type mojangProfilePayload struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (c *Client) LookupProfile(ctx context.Context, username string) (Profile, error) {
	trimmed := strings.TrimSpace(username)
	if !ValidateUsername(trimmed) {
		return Profile{}, ErrInvalidUsername
	}

	endpoint := c.baseURL + "/users/profiles/minecraft/" + url.PathEscape(trimmed)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return Profile{}, err
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return Profile{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusNoContent {
		return Profile{}, ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return Profile{}, fmt.Errorf("%w: status %d", ErrUnavailable, resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 32<<10))
	if err != nil {
		return Profile{}, fmt.Errorf("%w: read body: %v", ErrUnavailable, err)
	}

	var payload mojangProfilePayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return Profile{}, fmt.Errorf("%w: decode response: %v", ErrUnavailable, err)
	}
	parsedID, err := auth.ParseUUID(payload.ID)
	if err != nil || strings.TrimSpace(payload.Name) == "" {
		return Profile{}, fmt.Errorf("%w: malformed profile payload", ErrUnavailable)
	}

	return Profile{
		ID:   parsedID,
		Name: payload.Name,
	}, nil
}
