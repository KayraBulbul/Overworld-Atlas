package minecraft

import (
	"context"
	"errors"
	"log/slog"
	"syscall"
	"time"
)

func QueryStatus(ctx context.Context, address string) Status {
	status, err := GetStatus(ctx, address)
	if err == nil {
		return status
	}

	state := StateUnavailable
	if errors.Is(err, syscall.ECONNREFUSED) {
		state = StateOffline
	} else {
		slog.Warn("minecraft status probe failed", "address", address, "error", err)
	}

	return Status{
		State:     state,
		CheckedAt: time.Now().UTC(),
	}
}
