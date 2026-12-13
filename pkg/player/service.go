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
	playersRepo  *PlayersRepository
	teamsRepo    *team.TeamsRepository
	gamesService *game.GamesService
}

func NewPlayersService(playersRepo *PlayersRepository, teamsRepo *team.TeamsRepository, gamesService *game.GamesService) *PlayersService {
	return &PlayersService{playersRepo: playersRepo, teamsRepo: teamsRepo, gamesService: gamesService}
}

func (s PlayersService) CreatePlayer(ctx context.Context, request api.PlayersRequest, gameID, teamID int, sub string) (entity.Player, error) {
	teamByID, err := s.teamsRepo.FindByID(ctx, teamID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return entity.Player{}, apperror.ErrTeamNotFound
		}

		return entity.Player{}, err
	}

	if teamByID.GameID != gameID {
		return entity.Player{}, apperror.ErrTeamNotFound
	}

	var created entity.Player

	err = s.gamesService.WithinSetup(ctx, teamByID.GameID, sub, func(ctx context.Context, tx *gorm.DB, gameByID entity.Game) error {
		txRepo := NewPlayersRepository(tx)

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

func (s PlayersService) ownedPlayer(ctx context.Context, gameID, teamID, id int, sub string) (entity.Player, error) {
	player, err := s.playersRepo.FindPlayerByID(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return entity.Player{}, apperror.ErrPlayerNotFound
		}

		return entity.Player{}, err
	}

	if player.TeamID != teamID || player.Team.GameID != gameID {
		return entity.Player{}, apperror.ErrPlayerNotFound
	}

	if _, err := s.gamesService.FindByID(ctx, player.Team.GameID, sub); err != nil {
		return entity.Player{}, err
	}

	return player, nil
}

func (s PlayersService) UpdatePlayer(ctx context.Context, gameID, teamID, id int, request api.PlayersRequest, sub string) (entity.Player, error) {
	player, err := s.ownedPlayer(ctx, gameID, teamID, id, sub)
	if err != nil {
		return entity.Player{}, err
	}

	return s.playersRepo.UpdatePlayerName(ctx, &player, request.Name)
}

func (s PlayersService) DeletePlayer(ctx context.Context, gameID, teamID, id int, sub string) error {
	player, err := s.ownedPlayer(ctx, gameID, teamID, id, sub)
	if err != nil {
		return err
	}

	return s.gamesService.WithinSetup(ctx, player.Team.GameID, sub, func(ctx context.Context, tx *gorm.DB, _ entity.Game) error {
		return NewPlayersRepository(tx).DeletePlayer(ctx, id)
	})
}
