package handlers

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/KayraBulbul/Overworld-Atlas/api/internal/auth"
	"github.com/KayraBulbul/Overworld-Atlas/api/internal/respond"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

const maxJSONBodyBytes = 1 << 20 // 1 MiB

var (
	discordSnowflakeRe = regexp.MustCompile(`^[0-9]{15,22}$`)
	discordAvatarRe    = regexp.MustCompile(`^[A-Za-z0-9_]+$`)
)

// AccountPlayer represents a player record linked to an account.
type AccountPlayer struct {
	PlayerID    string      `json:"playerId"`
	MinecraftID pgtype.UUID `json:"minecraftId"`
	Username    string      `json:"username"`
}

// AccountProfile is the sanitized account payload returned to authenticated users and admins.
type AccountProfile struct {
	UserID            string         `json:"userId"`
	DiscordID         string         `json:"discordId"`
	DiscordUsername   string         `json:"discordUsername"`
	DiscordGlobalName *string        `json:"discordGlobalName"`
	DiscordAvatarURL  *string        `json:"discordAvatarUrl"`
	Role              string         `json:"role"`
	ThemePreference   *string        `json:"themePreference"`
	Player            *AccountPlayer `json:"player"`
	CanAuthor         bool           `json:"canAuthor"`
}

func buildDiscordAvatarURL(discordID string, avatar *string) *string {
	if avatar == nil {
		return nil
	}
	hash := strings.TrimSpace(*avatar)
	if hash == "" || !discordAvatarRe.MatchString(hash) || !discordSnowflakeRe.MatchString(discordID) {
		return nil
	}
	url := fmt.Sprintf("https://cdn.discordapp.com/avatars/%s/%s.png?size=128", discordID, hash)
	return &url
}

func accountProfileFromSession(u *auth.SessionUser) AccountProfile {
	profile := AccountProfile{
		UserID:            auth.FormatUUID(u.UserID),
		DiscordID:         u.DiscordID,
		DiscordUsername:   u.DiscordUsername,
		DiscordGlobalName: u.DiscordGlobalName,
		DiscordAvatarURL:  buildDiscordAvatarURL(u.DiscordID, u.DiscordAvatar),
		Role:              u.Role,
		ThemePreference:   u.ThemePreference,
		CanAuthor:         u.CanAuthor(),
	}
	if u.HasLinkedPlayer() {
		profile.Player = &AccountPlayer{
			PlayerID:    auth.FormatUUID(u.PlayerID),
			MinecraftID: u.MinecraftID,
			Username:    u.MinecraftUsername,
		}
	}
	return profile
}

func pgTextPtr(v pgtype.Text) *string {
	if !v.Valid {
		return nil
	}
	s := v.String
	return &s
}

func toPGText(v *string) pgtype.Text {
	if v == nil {
		return pgtype.Text{}
	}
	trimmed := strings.TrimSpace(*v)
	if trimmed == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: trimmed, Valid: true}
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	return decodeJSONBody(w, r, dst, false)
}

// decodeOptionalJSON is decodeJSON for endpoints where an absent body means "all defaults".
func decodeOptionalJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	return r.Body == nil || r.ContentLength == 0 || decodeJSONBody(w, r, dst, true)
}

func decodeJSONBody(w http.ResponseWriter, r *http.Request, dst any, optional bool) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		var maxBytesErr *http.MaxBytesError
		switch {
		case errors.Is(err, io.EOF) && optional:
			return true
		case errors.As(err, &maxBytesErr):
			respond.WithError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "Request body is too large.")
		case errors.Is(err, io.EOF):
			respond.WithError(w, http.StatusBadRequest, "validation_error", "Request body is required.")
		default:
			respond.WithError(w, http.StatusBadRequest, "validation_error", "Invalid JSON request body.")
		}
		return false
	}

	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		respond.WithError(w, http.StatusBadRequest, "validation_error", "Request body must contain a single JSON object.")
		return false
	}
	return true
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func isValidDiscordID(id string) bool {
	return discordSnowflakeRe.MatchString(id)
}

func isValidRole(role string) bool {
	switch role {
	case auth.RoleApplicant, auth.RoleMember, auth.RoleAdmin:
		return true
	default:
		return false
	}
}

// slugifyTitle converts a title into a URL-safe lowercase kebab-case slug, reserving "new".
func slugifyTitle(title string) string {
	var b strings.Builder
	prevDash := false

	for _, r := range strings.ToLower(strings.TrimSpace(title)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			prevDash = false
		case unicode.IsSpace(r) || r == '-' || r == '_' || r == '/' || r == '.':
			if b.Len() > 0 && !prevDash {
				b.WriteByte('-')
				prevDash = true
			}
		}
		if b.Len() >= 80 {
			break
		}
	}

	slug := strings.Trim(b.String(), "-")
	if slug == "" {
		slug = "entry"
	}
	if slug == "new" {
		slug = "new-entry"
	}
	return slug
}

func uniqueSlug(ctx context.Context, base string, exists func(context.Context, string) (bool, error)) (string, error) {
	taken, err := exists(ctx, base)
	if err != nil {
		return "", err
	}
	if !taken {
		return base, nil
	}

	for suffix := 2; suffix <= 50; suffix++ {
		candidate := fmt.Sprintf("%s-%d", base, suffix)
		taken, err := exists(ctx, candidate)
		if err != nil {
			return "", err
		}
		if !taken {
			return candidate, nil
		}
	}

	var rnd [4]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s-%s", base, hex.EncodeToString(rnd[:])), nil
}

// deriveExcerpt creates a compact plain-text excerpt from the first paragraph of body.
func deriveExcerpt(body string, maxRunes int) string {
	normalized := strings.ReplaceAll(strings.TrimSpace(body), "\r\n", "\n")
	firstPara := normalized
	if idx := strings.Index(normalized, "\n\n"); idx >= 0 {
		firstPara = normalized[:idx]
	}
	collapsed := strings.Join(strings.Fields(firstPara), " ")
	if utf8.RuneCountInString(collapsed) <= maxRunes {
		return collapsed
	}

	runes := []rune(collapsed)
	cut := maxRunes - 3
	if cut < 1 {
		cut = 1
	}
	truncated := strings.TrimSpace(string(runes[:cut]))
	if lastSpace := strings.LastIndex(truncated, " "); lastSpace > cut/2 {
		truncated = truncated[:lastSpace]
	}
	return strings.TrimRight(truncated, ".,;:- ") + "..."
}
