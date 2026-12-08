// Package auth provides authentication, session management, and Discord OAuth helpers.
package auth

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"
)

// NewUUID generates a random RFC 4122 version 4 UUID as a pgtype.UUID.
func NewUUID() (pgtype.UUID, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return pgtype.UUID{}, fmt.Errorf("generate uuid: %w", err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return pgtype.UUID{Bytes: b, Valid: true}, nil
}

// ParseUUID parses either a standard hyphenated UUID or a 32-character compact hex UUID.
func ParseUUID(raw string) (pgtype.UUID, error) {
	trimmed := strings.TrimSpace(raw)
	compact := strings.ReplaceAll(trimmed, "-", "")
	if len(compact) != 32 {
		return pgtype.UUID{}, fmt.Errorf("invalid uuid %q", raw)
	}
	if len(trimmed) != 32 && len(trimmed) != 36 {
		return pgtype.UUID{}, fmt.Errorf("invalid uuid %q", raw)
	}
	if len(trimmed) == 36 {
		if trimmed[8] != '-' || trimmed[13] != '-' || trimmed[18] != '-' || trimmed[23] != '-' {
			return pgtype.UUID{}, fmt.Errorf("invalid uuid %q", raw)
		}
	}

	decoded, err := hex.DecodeString(compact)
	if err != nil || len(decoded) != 16 {
		return pgtype.UUID{}, fmt.Errorf("invalid uuid %q", raw)
	}
	var b [16]byte
	copy(b[:], decoded)
	return pgtype.UUID{Bytes: b, Valid: true}, nil
}

// FormatUUID returns a canonical lowercase hyphenated UUID string, or "" if invalid.
func FormatUUID(id pgtype.UUID) string {
	if !id.Valid {
		return ""
	}
	b := id.Bytes
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
