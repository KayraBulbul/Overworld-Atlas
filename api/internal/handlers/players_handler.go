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
	MinecraftID pgtype.UUID `json:"minecraft_id"`
	Username    string      `json:"username"`
}

func NewPlayerHandler(queries *database.Queries, logger *slog.Logger) *PlayerHandler {
	return &PlayerHandler{
		queries: queries,
		logger:  logger,
	}
}

func (p *PlayerHandler) GetPlayersPageHandler(w http.ResponseWriter, r *http.Request) {
	pagination, errMsg := parsePagination(r)
	if errMsg != "" {
		respond.WithError(w, http.StatusBadRequest, "validation_error", errMsg)
		return
	}

	search := strings.TrimSpace(r.URL.Query().Get("search"))

	var (
		dbPlayers   []database.Player
		playerCount int64
		err         error
	)

	if search != "" {
		dbPlayers, err = p.queries.SearchPageOfPlayers(r.Context(), database.SearchPageOfPlayersParams{
			Limit:  pagination.pageSize,
			Offset: pagination.offset,
			Search: search,
		})
		if err != nil {
			respond.WithError(w, http.StatusInternalServerError, "database_error", "error getting player page")
			p.logger.Error("error searching player page from database", "error", err)
			return
		}

		playerCount, err = p.queries.GetSearchPlayerCount(r.Context(), search)
		if err != nil {
			respond.WithError(w, http.StatusInternalServerError, "database_error", "error getting player count")
			p.logger.Error("error getting searched player count from database", "error", err)
			return
		}
	} else {
		dbPlayers, err = p.queries.GetPageOfPlayers(r.Context(), database.GetPageOfPlayersParams{
			Limit:  pagination.pageSize,
			Offset: pagination.offset,
		})
		if err != nil {
			respond.WithError(w, http.StatusInternalServerError, "database_error", "error getting player page")
			p.logger.Error("error getting player page from database", "error", err)
			return
		}

		playerCount, err = p.queries.GetPlayerCount(r.Context())
		if err != nil {
			respond.WithError(w, http.StatusInternalServerError, "database_error", "error getting player count")
			p.logger.Error("error getting player count from database", "error", err)
			return
		}
	}

	players := make([]Player, 0, len(dbPlayers))
	for _, player := range dbPlayers {
		players = append(players, Player{
			MinecraftID: player.MinecraftID,
			Username:    player.Username,
		})
	}

	meta := buildPaginationMeta(pagination, playerCount)

	type response struct {
		Players    []Player `json:"players"`
		PageNum    uint32   `json:"page"`
		PageSize   uint32   `json:"page_size"`
		TotalItems uint32   `json:"total_items"`
		TotalPages uint32   `json:"total_pages"`
		Previous   bool     `json:"has_previous"`
		Next       bool     `json:"has_next"`
	}

	respond.WithJSON(w, http.StatusOK, response{
		Players:    players,
		PageNum:    meta.PageNum,
		PageSize:   meta.PageSize,
		TotalItems: meta.TotalItems,
		TotalPages: meta.TotalPages,
		Previous:   meta.Previous,
		Next:       meta.Next,
	})
}

func (p *PlayerHandler) GetPlayerByUsernameHandler(w http.ResponseWriter, r *http.Request) {
	username := r.PathValue("username")

	dbPlayer, err := p.queries.GetPlayerByUsername(r.Context(), username)
	if errors.Is(err, pgx.ErrNoRows) {
		respond.WithError(w, http.StatusNotFound, "player_not_found", "player not found")
		return
	}
	if err != nil {
		respond.WithError(w, http.StatusInternalServerError, "database_error", "error getting player from database")
		p.logger.Error("error getting player from database", "error", err)
		return
	}

	player := Player{MinecraftID: dbPlayer.MinecraftID, Username: dbPlayer.Username}

	respond.WithJSON(w, http.StatusOK, player)
}
