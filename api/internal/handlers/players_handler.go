package handlers

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	database "github.com/KayraBulbul/Overworld-Atlas/api/internal/database/generated"
	"github.com/KayraBulbul/Overworld-Atlas/api/internal/respond"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type PlayerHandler struct {
	queries *database.Queries
	logger  *slog.Logger
}

type Player struct {
	MinecraftID pgtype.UUID `json:"minecraftId"`
	Username    string      `json:"username"`
}

func NewPlayerHandler(queries *database.Queries, logger *slog.Logger) *PlayerHandler {
	return &PlayerHandler{queries: queries, logger: logger}
}

func (p *PlayerHandler) GetPlayersPageHandler(w http.ResponseWriter, r *http.Request) {
	pagination, errMsg := parsePagination(r)
	if errMsg != "" {
		respond.WithError(w, http.StatusBadRequest, "validation_error", errMsg)
		return
	}

	search := strings.TrimSpace(r.URL.Query().Get("search"))

	dbPlayers, err := p.queries.ListPlayersPage(r.Context(), database.ListPlayersPageParams{
		Limit:  pagination.pageSize,
		Offset: pagination.offset,
		Search: search,
	})
	if err != nil {
		serverError(w, p.logger, "error getting player page", err)
		return
	}

	playerCount, err := p.queries.CountPlayers(r.Context(), search)
	if err != nil {
		serverError(w, p.logger, "error getting player count", err)
		return
	}

	players := make([]Player, 0, len(dbPlayers))
	for _, player := range dbPlayers {
		players = append(players, Player{
			MinecraftID: player.MinecraftID,
			Username:    player.Username,
		})
	}

	respond.WithJSON(w, http.StatusOK, struct {
		Players []Player `json:"players"`
		paginationMeta
	}{
		Players:        players,
		paginationMeta: buildPaginationMeta(pagination, playerCount),
	})
}

func (p *PlayerHandler) GetPlayerByUsernameHandler(w http.ResponseWriter, r *http.Request) {
	username := strings.TrimSpace(r.PathValue("username"))

	dbPlayer, err := p.queries.GetPlayerByUsername(r.Context(), username)
	if errors.Is(err, pgx.ErrNoRows) {
		respond.WithError(w, http.StatusNotFound, "player_not_found", "player not found")
		return
	}
	if err != nil {
		serverError(w, p.logger, "error getting player from database", err)
		return
	}

	respond.WithJSON(w, http.StatusOK, Player{
		MinecraftID: dbPlayer.MinecraftID,
		Username:    dbPlayer.Username,
	})
}
