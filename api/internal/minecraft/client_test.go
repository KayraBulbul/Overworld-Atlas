package minecraft

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"net"
	"testing"
	"time"
)

func encodeJSONPacket(packetID int32, jsonPayload string) []byte {
	payload := appendVarInt(nil, int32(len(jsonPayload)))
	payload = append(payload, jsonPayload...)
	return appendPacket(nil, packetID, payload)
}

func startFakeSLPServer(t *testing.T, respond func(conn net.Conn)) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })

	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		respond(conn)
	}()

	return ln.Addr().String()
}

func TestBuildStatusProbeEncodesNegativeProtocolVarInt(t *testing.T) {
	raw := buildStatusProbeBytes(-1, "mc.example", 25565)
	r := bufio.NewReader(bytes.NewReader(raw))

	id1, handshake, err := readPacket(r, maxPacketSize)
	if err != nil || id1 != 0 {
		t.Fatalf("handshake packet id=%d err=%v", id1, err)
	}
	// -1 as unsigned 32-bit VarInt is ff ff ff ff 0f (5 bytes).
	wantNegOne := []byte{0xff, 0xff, 0xff, 0xff, 0x0f}
	if !bytes.HasPrefix(handshake, wantNegOne) {
		t.Fatalf("handshake prefix = %x, want %x", handshake[:5], wantNegOne)
	}

	id2, statusReq, err := readPacket(r, maxPacketSize)
	if err != nil || id2 != 0 || len(statusReq) != 0 {
		t.Fatalf("status request packet id=%d len=%d err=%v", id2, len(statusReq), err)
	}
}

func TestGetStatusValidResponses(t *testing.T) {
	tests := []struct {
		name            string
		json            string
		wantOnline      int
		wantMax         int
		wantSampleAvail bool
		wantPlayers     int
	}{
		{
			name:            "online with player sample",
			json:            `{"version":{"name":"26.2","protocol":776},"players":{"max":20,"online":2,"sample":[{"name":"MagicGN","id":"u1"},{"name":"StoneLark","id":"u2"}]}}`,
			wantOnline:      2,
			wantMax:         20,
			wantSampleAvail: true,
			wantPlayers:     2,
		},
		{
			name:            "online without player sample",
			json:            `{"version":{"name":"26.2","protocol":776},"players":{"max":20,"online":3}}`,
			wantOnline:      3,
			wantMax:         20,
			wantSampleAvail: false,
			wantPlayers:     0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			addr := startFakeSLPServer(t, func(conn net.Conn) {
				r := bufio.NewReader(conn)
				_, _, _ = readPacket(r, maxPacketSize)
				_, _, _ = readPacket(r, maxPacketSize)
				_, _ = conn.Write(encodeJSONPacket(0, tc.json))
			})

			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()

			got, err := GetStatus(ctx, addr)
			if err != nil {
				t.Fatalf("GetStatus() error = %v", err)
			}
			if got.State != StateOnline || *got.OnlinePlayers != tc.wantOnline || *got.MaxPlayers != tc.wantMax {
				t.Fatalf("unexpected status: %+v", got)
			}
			if *got.PlayerSampleAvailable != tc.wantSampleAvail || len(got.Players) != tc.wantPlayers {
				t.Fatalf("sampleAvail=%v players=%d", *got.PlayerSampleAvailable, len(got.Players))
			}
		})
	}
}

func TestGetStatusProtocolAndTransportErrors(t *testing.T) {
	oversizedFrame := appendVarInt(nil, maxPacketSize+1)

	tests := []struct {
		name    string
		reply   []byte
		wantErr error
	}{
		{"truncated empty response", nil, ErrTransport},
		{"oversized packet rejected before allocation", oversizedFrame, ErrTransport},
		{"wrong packet ID", encodeJSONPacket(1, `{}`), ErrProtocol},
		{"truncated string payload", appendPacket(nil, 0, []byte{0x10, 'a', 'b'}), ErrProtocol},
		{"malformed JSON", encodeJSONPacket(0, `{not json`), ErrProtocol},
		{"missing version", encodeJSONPacket(0, `{"players":{"max":20,"online":0}}`), ErrProtocol},
		{"missing players", encodeJSONPacket(0, `{"version":{"name":"26.2","protocol":776}}`), ErrProtocol},
		{"negative online", encodeJSONPacket(0, `{"version":{"name":"26.2","protocol":776},"players":{"max":20,"online":-1}}`), ErrProtocol},
		{"online exceeds max", encodeJSONPacket(0, `{"version":{"name":"26.2","protocol":776},"players":{"max":5,"online":6}}`), ErrProtocol},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			addr := startFakeSLPServer(t, func(conn net.Conn) {
				r := bufio.NewReader(conn)
				_, _, _ = readPacket(r, maxPacketSize)
				_, _, _ = readPacket(r, maxPacketSize)
				if len(tc.reply) > 0 {
					_, _ = conn.Write(tc.reply)
				}
			})

			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()

			_, err := GetStatus(ctx, addr)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("GetStatus() err = %v, want %v", err, tc.wantErr)
			}
		})
	}
}
