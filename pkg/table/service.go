package table

import (
	"context"
	"errors"
	"fmt"
	"math"

	"gorm.io/gorm"

	"github.com/henok321/knobel-manager-service/gen/api"
	"github.com/henok321/knobel-manager-service/pkg/apperror"
	"github.com/henok321/knobel-manager-service/pkg/entity"
	"github.com/henok321/knobel-manager-service/pkg/game"
)

type TablesService struct {
	repo         *TablesRepository
	gamesService *game.GamesService
}

func NewTablesService(repo *TablesRepository, gamesService *game.GamesService) *TablesService {
	return &TablesService{repo: repo, gamesService: gamesService}
}

func (t *TablesService) FindTables(ctx context.Context, gameID, roundNumber int, sub string) ([]entity.GameTable, error) {
	gameByID, err := t.gamesService.FindByID(ctx, gameID, sub)
	if err != nil {
		return nil, err
	}

	for _, round := range gameByID.Rounds {
		if round.RoundNumber != roundNumber {
			continue
		}

		tables := make([]entity.GameTable, len(round.Tables))
		for i, gameTable := range round.Tables {
			tables[i] = *gameTable
		}

		return tables, nil
	}

	return nil, apperror.ErrRoundOrTableNotFound
}

func (t *TablesService) FindTable(ctx context.Context, gameID, roundNumber, tableNumber int, sub string) (entity.GameTable, error) {
	tables, err := t.FindTables(ctx, gameID, roundNumber, sub)
	if err != nil {
		return entity.GameTable{}, err
	}

	for _, gameTable := range tables {
		if gameTable.TableNumber == tableNumber {
			return gameTable, nil
		}
	}

	return entity.GameTable{}, apperror.ErrRoundOrTableNotFound
}

func (t *TablesService) UpdateScore(ctx context.Context, gameID, roundNumber, tableNumber int, sub string, scoresRequest api.ScoresRequest) (entity.GameTable, error) {
	for _, score := range scoresRequest.Scores {
		if score.Score < math.MinInt32 || score.Score > math.MaxInt32 {
			return entity.GameTable{}, apperror.ErrInvalidScore
		}
	}

	var updated entity.GameTable

	err := t.repo.WithinTransaction(ctx, func(ctx context.Context, tx *gorm.DB) error {
		// The game row lock serializes score writes against each other and against a status transition.
		// A foreign game answers ErrRoundOrTableNotFound, so a missing one must not answer differently.
		lockedGame, err := game.NewGamesRepository(tx).LockGame(ctx, gameID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return apperror.ErrRoundOrTableNotFound
			}

			return fmt.Errorf("cannot lock game: %w", err)
		}

		txRepo := NewTablesRepository(tx)

		table, err := txRepo.FindTable(ctx, sub, gameID, roundNumber, tableNumber)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return apperror.ErrRoundOrTableNotFound
			}

			return fmt.Errorf("cannot find table: %w", err)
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
