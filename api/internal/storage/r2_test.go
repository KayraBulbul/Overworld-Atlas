package storage

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestDetectImageMIME(t *testing.T) {
	cases := []struct {
		name   string
		prefix []byte
		want   string
	}{
		{"png", []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00}, "image/png"},
		{"jpeg", []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00}, "image/jpeg"},
		{"webp", []byte("RIFF\x24\x00\x00\x00WEBPVP8 "), "image/webp"},
		{"svg", []byte("<svg xmlns='http://www.w3.org/2000/svg'></svg>"), ""},
		{"html", []byte("<html><script>alert(1)</script></html>"), ""},
		{"gif", []byte("GIF89a\x01\x00"), ""},
		{"empty", nil, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := DetectImageMIME(tc.prefix); got != tc.want {
				t.Fatalf("DetectImageMIME(%s) = %q, want %q", tc.name, got, tc.want)
			}
		})
	}
}

func TestR2ClientPresignAndPublicURL(t *testing.T) {
	disabled := NewR2Client(R2Config{})
	if disabled.Enabled() {
		t.Fatalf("expected disabled client when config is empty")
	}
	if _, err := disabled.PresignPut(context.Background(), "screenshots/orig/a.png", "image/png", 1024, "public, max-age=31536000, immutable", 5*time.Minute); err == nil {
		t.Fatalf("expected error from disabled PresignPut")
	}

	client := NewR2Client(R2Config{
		Endpoint:        "https://abc123.r2.cloudflarestorage.com/",
		Bucket:          "overworld-atlas-media",
		AccessKeyID:     "test-access-key",
		SecretAccessKey: "test-secret-key",
		PublicBaseURL:   "https://media.wemissher.com/",
	})
	if !client.Enabled() {
		t.Fatalf("expected enabled R2 client")
	}
	if got := client.PublicURL("screenshots/orig/test.png"); got != "https://media.wemissher.com/screenshots/orig/test.png" {
		t.Fatalf("PublicURL = %q", got)
	}

	put, err := client.PresignPut(
		context.Background(),
		"screenshots/orig/test.png",
		"image/png",
		2048,
		"public, max-age=31536000, immutable",
		10*time.Minute,
	)
	if err != nil {
		t.Fatalf("PresignPut error: %v", err)
	}
	parsed, err := url.Parse(put.URL)
	if err != nil {
		t.Fatalf("parse presigned URL: %v", err)
	}
	if parsed.Host != "abc123.r2.cloudflarestorage.com" || parsed.Path != "/overworld-atlas-media/screenshots/orig/test.png" {
		t.Fatalf("unexpected path-style presigned URL: %s", put.URL)
	}
	if strings.Contains(parsed.RawQuery, "x-amz-checksum") {
		t.Fatalf("presigned URL should not include automatic checksum params for R2 browser PUTs: %s", put.URL)
	}
	if put.Headers["Content-Type"] != "image/png" || put.Headers["Cache-Control"] != "public, max-age=31536000, immutable" {
		t.Fatalf("unexpected headers: %+v", put.Headers)
	}
}
