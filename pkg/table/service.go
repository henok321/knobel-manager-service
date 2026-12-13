package table

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"github.com/henok321/knobel-manager-service/gen/api"
	"github.com/henok321/knobel-manager-service/pkg/apperror"
	"github.com/henok321/knobel-manager-service/pkg/entity"
	"github.com/henok321/knobel-manager-service/pkg/game"
)

type TablesService struct {
	repo *TablesRepository
}

func NewTablesService(repo *TablesRepository) *TablesService {
	return &TablesService{repo}
}

func (t *TablesService) UpdateScore(ctx context.Context, gameID, roundNumber, tableNumber int, sub string, scoresRequest api.ScoresRequest) (entity.GameTable, error) {
	var updated entity.GameTable

	err := t.repo.WithinTransaction(ctx, func(ctx context.Context, tx *gorm.DB) error {
		// The game row lock serializes score writes against each other and against a status transition.
		lockedGame, err := game.NewGamesRepository(tx).LockGame(ctx, gameID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return apperror.ErrGameNotFound
			}

			return fmt.Errorf("cannot lock game: %w", err)
		}

		txRepo := NewTablesRepository(tx)

		table, err := txRepo.FindTable(ctx, sub, gameID, roundNumber, tableNumber)
		if err != nil {
			return apperror.ErrRoundOrTableNotFound
		}

		if lockedGame.Status != entity.StatusInProgress {
			return apperror.ErrGameNotInProgress
		}

		if len(scoresRequest.Scores) != len(table.Players) {
			return apperror.ErrInvalidScore
		}

		seatedPlayers := make(map[int]bool, len(table.Players))
		for _, player := range table.Players {
			seatedPlayers[player.ID] = true
		}

		existingScores := make(map[int]*entity.Score)
		for _, score := range table.Scores {
			existingScores[score.PlayerID] = score
		}

		scores := make([]*entity.Score, 0, len(table.Players))
		for _, s := range scoresRequest.Scores {
			if !seatedPlayers[s.PlayerId] {
				return apperror.ErrInvalidScore
			}

			delete(seatedPlayers, s.PlayerId)

			if existingScore, exists := existingScores[s.PlayerId]; exists {
				existingScore.Score = s.Score
				scores = append(scores, existingScore)
			} else {
				scores = append(scores, &entity.Score{
					PlayerID: s.PlayerId,
					TableID:  table.ID,
					Score:    s.Score,
				})
			}
		}

		table.Scores = scores

		updated, err = txRepo.UpdateTable(ctx, &table)

		return err
	})

	return updated, err
}
