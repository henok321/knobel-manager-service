package table

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"github.com/henok321/knobel-manager-service/gen/api"
	"github.com/henok321/knobel-manager-service/pkg/apperror"
	"github.com/henok321/knobel-manager-service/pkg/entity"
)

type TablesService struct {
	repo *TablesRepository
}

func NewTablesService(repo *TablesRepository) *TablesService {
	return &TablesService{repo}
}

func (t *TablesService) UpdateScore(ctx context.Context, gameID, roundNumber, tableNumber int, sub string, scoresRequest api.ScoresRequest) (entity.GameTable, error) {
	table, err := t.repo.FindTable(ctx, sub, gameID, roundNumber, tableNumber)
	if err != nil {
		return entity.GameTable{}, apperror.ErrRoundOrTableNotFound
	}

	status, err := t.repo.GameStatus(ctx, gameID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return entity.GameTable{}, apperror.ErrGameNotFound
		}

		return entity.GameTable{}, err
	}

	if status != entity.StatusInProgress {
		return entity.GameTable{}, apperror.ErrGameNotInProgress
	}

	if len(scoresRequest.Scores) != len(table.Players) {
		return entity.GameTable{}, apperror.ErrInvalidScore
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
			return entity.GameTable{}, apperror.ErrInvalidScore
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

	table, err = t.repo.UpdateTable(ctx, &table)
	if err != nil {
		return entity.GameTable{}, err
	}

	return table, nil
}
