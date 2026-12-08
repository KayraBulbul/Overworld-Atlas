// Package minecraft handles Minecraft Server List Ping (SLP) status probes and caching.
package minecraft

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"time"
)

type State string

const (
	StateOnline      State = "online"
	StateOffline     State = "offline"
	StateUnavailable State = "unavailable"
)

type Player struct {
	Username string `json:"username"`
	UUID     string `json:"uuid"`
}

type Status struct {
	State                 State     `json:"state"`
	OnlinePlayers         *int      `json:"online_players"`
	MaxPlayers            *int      `json:"max_players"`
	PlayerSampleAvailable *bool     `json:"player_sample_available"`
	Players               []Player  `json:"players"`
	Version               *string   `json:"version"`
	ProtocolVersion       *int      `json:"protocol_version"`
	CheckedAt             time.Time `json:"checked_at"`
	Stale                 bool      `json:"stale"`
	Cached                bool      `json:"cached"`
}

type statusResponse struct {
	Version *struct {
		Name     string `json:"name"`
		Protocol int    `json:"protocol"`
	} `json:"version"`
	Players *struct {
		Max    int             `json:"max"`
		Online int             `json:"online"`
		Sample []sampledPlayer `json:"sample"`
	} `json:"players"`
}

type sampledPlayer struct {
	Name string `json:"name"`
	ID   string `json:"id"`
}

var (
	ErrTransport = errors.New("minecraft transport error")
	ErrProtocol  = errors.New("minecraft protocol error")
)

const maxPacketSize = 1 << 20

func appendVarInt(dst []byte, v int32) []byte {
	return binary.AppendUvarint(dst, uint64(uint32(v)))
}

func appendPacket(dst []byte, packetID int32, payload []byte) []byte {
	body := appendVarInt(make([]byte, 0, 5+len(payload)), packetID)
	body = append(body, payload...)
	dst = appendVarInt(dst, int32(len(body)))
	return append(dst, body...)
}

func buildStatusProbeBytes(protocolVersion int32, host string, port uint16) []byte {
	handshake := make([]byte, 0, 16+len(host))
	handshake = appendVarInt(handshake, protocolVersion)
	handshake = appendVarInt(handshake, int32(len(host)))
	handshake = append(handshake, host...)
	handshake = binary.BigEndian.AppendUint16(handshake, port)
	handshake = appendVarInt(handshake, 1) // next state: status

	buf := make([]byte, 0, len(handshake)+16)
	buf = appendPacket(buf, 0, handshake)
	buf = appendPacket(buf, 0, nil)
	return buf
}

func readPacket(r *bufio.Reader, maxSize int) (int32, []byte, error) {
	rawLen, err := binary.ReadUvarint(r)
	if err != nil {
		return 0, nil, err
	}
	if rawLen == 0 || rawLen > uint64(maxSize) {
		return 0, nil, errors.New("invalid packet length")
	}

	frame := make([]byte, int(rawLen))
	if _, err := io.ReadFull(r, frame); err != nil {
		return 0, nil, err
	}

	rawID, n := binary.Uvarint(frame)
	if n <= 0 || rawID > 0xFFFFFFFF {
		return 0, nil, errors.New("invalid packet ID")
	}

	return int32(uint32(rawID)), frame[n:], nil
}

func readString(payload []byte, maxLength int) (string, error) {
	rawLen, n := binary.Uvarint(payload)
	if n <= 0 || rawLen > uint64(maxLength) {
		return "", errors.New("invalid string length")
	}
	rest := payload[n:]
	if uint64(len(rest)) < rawLen {
		return "", io.ErrUnexpectedEOF
	}
	return string(rest[:rawLen]), nil
}

func GetStatus(ctx context.Context, address string) (Status, error) {
	host, portText, err := net.SplitHostPort(address)
	if err != nil {
		return Status{}, fmt.Errorf("invalid Minecraft address %q: %w", address, err)
	}
	portNumber, err := strconv.ParseUint(portText, 10, 16)
	if err != nil {
		return Status{}, fmt.Errorf("invalid Minecraft port %q: %w", portText, err)
	}

	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return Status{}, fmt.Errorf("%w: connect: %w", ErrTransport, err)
	}
	defer conn.Close()

	if deadline, ok := ctx.Deadline(); ok {
		if err := conn.SetDeadline(deadline); err != nil {
			return Status{}, fmt.Errorf("set connection deadline: %w", err)
		}
	}

	if _, err := conn.Write(buildStatusProbeBytes(-1, host, uint16(portNumber))); err != nil {
		return Status{}, fmt.Errorf("%w: send status probe: %w", ErrTransport, err)
	}

	packetID, payload, err := readPacket(bufio.NewReader(conn), maxPacketSize)
	if err != nil {
		return Status{}, fmt.Errorf("%w: read status response: %w", ErrTransport, err)
	}
	if packetID != 0 {
		return Status{}, fmt.Errorf("%w: unexpected status response packet ID %d", ErrProtocol, packetID)
	}

	statusJSON, err := readString(payload, maxPacketSize)
	if err != nil {
		return Status{}, fmt.Errorf("%w: decode status response string: %v", ErrProtocol, err)
	}

	var response statusResponse
	if err := json.Unmarshal([]byte(statusJSON), &response); err != nil {
		return Status{}, fmt.Errorf("%w: decode status response JSON: %v", ErrProtocol, err)
	}

	if response.Version == nil {
		return Status{}, fmt.Errorf("%w: missing version", ErrProtocol)
	}
	if response.Players == nil {
		return Status{}, fmt.Errorf("%w: missing players", ErrProtocol)
	}
	if response.Players.Max < 0 || response.Players.Online < 0 {
		return Status{}, fmt.Errorf("%w: negative player count", ErrProtocol)
	}
	if response.Players.Online > response.Players.Max {
		return Status{}, fmt.Errorf("%w: online players exceeds maximum players", ErrProtocol)
	}

	players := make([]Player, 0, len(response.Players.Sample))
	for _, sampled := range response.Players.Sample {
		players = append(players, Player{
			Username: sampled.Name,
			UUID:     sampled.ID,
		})
	}
	sampleAvailable := response.Players.Sample != nil

	return Status{
		State:                 StateOnline,
		OnlinePlayers:         &response.Players.Online,
		MaxPlayers:            &response.Players.Max,
		PlayerSampleAvailable: &sampleAvailable,
		Players:               players,
		Version:               &response.Version.Name,
		ProtocolVersion:       &response.Version.Protocol,
		CheckedAt:             time.Now().UTC(),
	}, nil
}
