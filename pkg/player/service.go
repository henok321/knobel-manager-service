package player

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"github.com/henok321/knobel-manager-service/gen/api"
	"github.com/henok321/knobel-manager-service/pkg/apperror"
	"github.com/henok321/knobel-manager-service/pkg/entity"
	"github.com/henok321/knobel-manager-service/pkg/game"
	"github.com/henok321/knobel-manager-service/pkg/team"
)

type PlayersService struct {
	gamesService *game.GamesService
}

func NewPlayersService(gamesService *game.GamesService) *PlayersService {
	return &PlayersService{gamesService: gamesService}
}

func (s PlayersService) CreatePlayer(ctx context.Context, request api.PlayersRequest, gameID, teamID int, sub string) (entity.Player, error) {
	if err := entity.ValidateName(request.Name); err != nil {
		return entity.Player{}, err
	}

	var created entity.Player

	err := s.gamesService.WithinSetup(ctx, gameID, sub, func(ctx context.Context, tx *gorm.DB, gameByID entity.Game) error {
		txRepo := NewPlayersRepository(tx)

		teamByID, err := team.NewTeamsRepository(tx).FindByID(ctx, teamID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return apperror.ErrTeamNotFound
			}

			return err
		}

		if teamByID.GameID != gameID {
			return apperror.ErrTeamNotFound
		}

		count, err := txRepo.CountByTeam(ctx, teamID)
		if err != nil {
			return err
		}

		if count >= gameByID.TeamSize {
			return apperror.ErrTeamSizeNotAllowed
		}

		player := entity.Player{Name: request.Name, TeamID: teamID}

		saved, err := txRepo.CreatePlayer(ctx, &player)
		if err != nil {
			return err
		}

		created = saved

		return nil
	})

	return created, err
}

func findPlayer(ctx context.Context, repo *PlayersRepository, gameID, teamID, id int) (entity.Player, error) {
	player, err := repo.FindPlayerByID(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return entity.Player{}, apperror.ErrPlayerNotFound
		}

		return entity.Player{}, err
	}

	if player.TeamID != teamID || player.Team.GameID != gameID {
		return entity.Player{}, apperror.ErrPlayerNotFound
	}

	return player, nil
}

func (s PlayersService) UpdatePlayer(ctx context.Context, gameID, teamID, id int, request api.PlayersRequest, sub string) (entity.Player, error) {
	if err := entity.ValidateName(request.Name); err != nil {
		return entity.Player{}, err
	}

	var updated entity.Player

	err := s.gamesService.WithinGameLock(ctx, gameID, sub, func(ctx context.Context, tx *gorm.DB, _ entity.Game) error {
		txRepo := NewPlayersRepository(tx)

		player, err := findPlayer(ctx, txRepo, gameID, teamID, id)
		if err != nil {
			return err
		}

		updated, err = txRepo.UpdatePlayerName(ctx, &player, request.Name)

		return err
	})

	return updated, err
}

func (s PlayersService) DeletePlayer(ctx context.Context, gameID, teamID, id int, sub string) error {
	return s.gamesService.WithinSetup(ctx, gameID, sub, func(ctx context.Context, tx *gorm.DB, _ entity.Game) error {
		txRepo := NewPlayersRepository(tx)

		if _, err := findPlayer(ctx, txRepo, gameID, teamID, id); err != nil {
			return err
		}

		return txRepo.DeletePlayer(ctx, id)
	})
}
