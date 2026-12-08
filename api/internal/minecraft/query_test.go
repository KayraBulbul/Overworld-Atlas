package minecraft

import (
	"context"
	"net"
	"testing"
	"time"
)

func TestQueryStatusReturnsOfflineWhenConnectionIsRefused(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen() error = %v", err)
	}
	address := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatalf("listener.Close() error = %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	status := QueryStatus(ctx, address)

	if status.State != StateOffline {
		t.Fatalf("status.State = %v, want %v", status.State, StateOffline)
	}
	if status.OnlinePlayers != nil || status.MaxPlayers != nil || status.Version != nil || status.ProtocolVersion != nil {
		t.Fatalf("expected nil online metadata, got %+v", status)
	}
	if status.CheckedAt.IsZero() {
		t.Fatal("status.CheckedAt is zero, want query timestamp")
	}
	if status.Stale {
		t.Fatal("status.Stale = true, want false")
	}
}

func TestQueryStatusReturnsUnavailableOnTimeout(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen() error = %v", err)
	}
	defer listener.Close()

	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		time.Sleep(200 * time.Millisecond)
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	status := QueryStatus(ctx, listener.Addr().String())

	if status.State != StateUnavailable {
		t.Fatalf("status.State = %v, want %v", status.State, StateUnavailable)
	}
	if status.OnlinePlayers != nil || status.Version != nil {
		t.Fatalf("expected nil online metadata, got %+v", status)
	}
	if status.CheckedAt.IsZero() {
		t.Fatal("status.CheckedAt is zero, want query timestamp")
	}
	if status.Stale {
		t.Fatal("status.Stale = true, want false")
	}
}
