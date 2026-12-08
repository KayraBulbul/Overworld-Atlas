package mojang

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/KayraBulbul/Overworld-Atlas/api/internal/auth"
)

func TestLookupProfile(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/users/profiles/minecraft/Spizl":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"11223344556677889900aabbccddeeff","name":"Spizl"}`))
		case "/users/profiles/minecraft/GhostPlayer":
			w.WriteHeader(http.StatusNotFound)
		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer srv.Close()

	client := NewClient(srv.URL)

	profile, err := client.LookupProfile(context.Background(), "Spizl")
	if err != nil {
		t.Fatalf("LookupProfile(Spizl) error = %v", err)
	}
	if profile.Name != "Spizl" || auth.FormatUUID(profile.ID) != "11223344-5566-7788-9900-aabbccddeeff" {
		t.Fatalf("unexpected profile: %+v", profile)
	}

	if _, err := client.LookupProfile(context.Background(), "GhostPlayer"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing player error = %v, want ErrNotFound", err)
	}

	if _, err := client.LookupProfile(context.Background(), "bad name!"); !errors.Is(err, ErrInvalidUsername) {
		t.Fatalf("invalid username error = %v, want ErrInvalidUsername", err)
	}

	if _, err := client.LookupProfile(context.Background(), "BoomUser"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("server error = %v, want ErrUnavailable", err)
	}
}
