package game

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/henok321/knobel-manager-service/api/middleware"
	"github.com/henok321/knobel-manager-service/gen/api"
	"github.com/henok321/knobel-manager-service/pkg/apperror"
	"github.com/henok321/knobel-manager-service/pkg/entity"
	"github.com/henok321/knobel-manager-service/pkg/setup"
)

type GamesService struct {
	repo  *GamesRepository
	users middleware.FirebaseAuth
}

func NewGamesService(repo *GamesRepository, users middleware.FirebaseAuth) *GamesService {
	return &GamesService{repo, users}
}

func (s *GamesService) FindAllByOwner(ctx context.Context, sub string) ([]entity.Game, error) {
	return s.repo.FindAllByOwner(ctx, sub)
}

func requireAccess(ctx context.Context, repo *GamesRepository, game entity.Game, err error, sub string) (entity.Game, error) {
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return entity.Game{}, apperror.ErrGameNotFound
		}

		return entity.Game{}, err
	}

	if !entity.IsOwner(game, sub) {
		superAdmin, err := repo.IsSuperAdmin(ctx, sub)
		if err != nil {
			return entity.Game{}, err
		}

		if !superAdmin {
			return entity.Game{}, apperror.ErrNotOwner
		}
	}

	return game, nil
}

func (s *GamesService) FindByID(ctx context.Context, id int, sub string) (entity.Game, error) {
	game, err := s.repo.FindByID(ctx, id)

	return requireAccess(ctx, s.repo, game, err, sub)
}

func (s *GamesService) CreateGame(ctx context.Context, sub string, game *api.GameCreateRequest) (entity.Game, error) {
	if err := entity.ValidateGameConfig(game.Name, game.TeamSize, game.TableSize, game.NumberOfRounds); err != nil {
		return entity.Game{}, err
	}

	gameModel := entity.Game{
		Name:           game.Name,
		TeamSize:       game.TeamSize,
		TableSize:      game.TableSize,
		NumberOfRounds: game.NumberOfRounds,
		Owners:         []*entity.GameOwner{{OwnerSub: sub}},
		Status:         entity.StatusSetup,
	}

	return s.repo.CreateGame(ctx, &gameModel)
}

// Returns the locked game with Owners preloaded and nothing else: Teams and Rounds are always nil.
func lockGame(ctx context.Context, txRepo *GamesRepository, gameID int, sub string) (entity.Game, error) {
	game, err := txRepo.LockGame(ctx, gameID)

	return requireAccess(ctx, txRepo, game, err, sub)
}

func (s *GamesService) UpdateGame(ctx context.Context, id int, sub string, request api.GameUpdateRequest) (entity.Game, error) {
	if err := entity.ValidateGameConfig(request.Name, request.TeamSize, request.TableSize, request.NumberOfRounds); err != nil {
		return entity.Game{}, err
	}

	var updated entity.Game

	err := s.repo.WithinTransaction(ctx, func(ctx context.Context, txRepo *GamesRepository) error {
		if _, err := lockGame(ctx, txRepo, id, sub); err != nil {
			return err
		}

		gameByID, err := txRepo.FindByID(ctx, id)
		if err != nil {
			return err
		}

		counts, err := txRepo.CountRelated(ctx, id)
		if err != nil {
			return err
		}

		configChanged := request.TeamSize != gameByID.TeamSize ||
			request.TableSize != gameByID.TableSize ||
			request.NumberOfRounds != gameByID.NumberOfRounds

		if configChanged {
			if err := entity.EnsureSetupNotAssigned(gameByID.Status, counts.Rounds); err != nil {
				return err
			}
		}

		if request.Status != nil {
			if err := ensureTransitionAllowed(gameByID, counts, entity.GameStatus(*request.Status)); err != nil {
				return err
			}

			gameByID.Status = entity.GameStatus(*request.Status)
		}

		gameByID.Name = request.Name
		gameByID.TeamSize = request.TeamSize
		gameByID.TableSize = request.TableSize
		gameByID.NumberOfRounds = request.NumberOfRounds

		updated, err = txRepo.UpdateGame(ctx, &gameByID)

		return err
	})

	return updated, err
}

func ensureTransitionAllowed(game entity.Game, counts Counts, next entity.GameStatus) error {
	if game.Status == next {
		return nil
	}

	switch {
	case game.Status == entity.StatusSetup && next == entity.StatusInProgress:
		if counts.Rounds != game.NumberOfRounds {
			return apperror.ErrInvalidGameSetup
		}

		if !setup.IsAssignable(teamsMap(game), game.TeamSize, game.TableSize) {
			return apperror.ErrInvalidGameSetup
		}

		return nil
	case game.Status == entity.StatusInProgress && next == entity.StatusCompleted:
		if counts.Scores < counts.Players*game.NumberOfRounds {
			return apperror.ErrGameIncomplete
		}

		return nil
	case game.Status == entity.StatusInProgress && next == entity.StatusSetup:
		if counts.Scores > 0 {
			return apperror.ErrInvalidStatusTransition
		}

		return nil
	default:
		return apperror.ErrInvalidStatusTransition
	}
}

// Runs write under the game row lock without the setup guards, for changes that stay legal in every status.
func (s *GamesService) WithinGameLock(ctx context.Context, gameID int, sub string, write func(ctx context.Context, tx *gorm.DB, game entity.Game) error) error {
	return s.repo.WithinTransaction(ctx, func(ctx context.Context, txRepo *GamesRepository) error {
		game, err := lockGame(ctx, txRepo, gameID, sub)
		if err != nil {
			return err
		}

		return write(ctx, txRepo.db, game)
	})
}

func (s *GamesService) WithinSetup(ctx context.Context, gameID int, sub string, write func(ctx context.Context, tx *gorm.DB, game entity.Game) error) error {
	return s.repo.WithinTransaction(ctx, func(ctx context.Context, txRepo *GamesRepository) error {
		game, err := lockGame(ctx, txRepo, gameID, sub)
		if err != nil {
			return err
		}

		counts, err := txRepo.CountRelated(ctx, gameID)
		if err != nil {
			return err
		}

		if err := entity.EnsureSetupNotAssigned(game.Status, counts.Rounds); err != nil {
			return err
		}

		return write(ctx, txRepo.db, game)
	})
}

func (s *GamesService) ResetSetup(ctx context.Context, gameID int, sub string) error {
	return s.repo.WithinTransaction(ctx, func(ctx context.Context, txRepo *GamesRepository) error {
		game, err := lockGame(ctx, txRepo, gameID, sub)
		if err != nil {
			return err
		}

		if game.Status != entity.StatusSetup {
			return apperror.ErrGameNotEditable
		}

		return txRepo.ResetGameTables(ctx, gameID)
	})
}

func teamsMap(game entity.Game) map[int][]int {
	teams := make(map[int][]int, len(game.Teams))

	for _, team := range game.Teams {
		teams[team.ID] = make([]int, 0, len(team.Players))

		for _, player := range team.Players {
			teams[team.ID] = append(teams[team.ID], player.ID)
		}
	}

	return teams
}

func (s *GamesService) DeleteGame(ctx context.Context, id int, sub string) error {
	return s.repo.WithinTransaction(ctx, func(ctx context.Context, txRepo *GamesRepository) error {
		if _, err := lockGame(ctx, txRepo, id, sub); err != nil {
			return err
		}

		return txRepo.DeleteGame(ctx, id)
	})
}

func (s *GamesService) AddOwner(ctx context.Context, gameID int, callerSub, email string) (entity.Game, error) {
	// Authorize before the Firebase lookup so a stranger cannot probe which emails exist.
	if _, err := s.FindByID(ctx, gameID, callerSub); err != nil {
		return entity.Game{}, err
	}

	// Firebase rejects a malformed address itself, with an error that is not "user not found".
	email = strings.TrimSpace(email)
	if address, err := mail.ParseAddress(email); err != nil || address.Address != email {
		return entity.Game{}, apperror.ErrUserNotFound
	}

	record, err := s.users.GetUserByEmail(ctx, email)
	if err != nil {
		if middleware.IsUserNotFound(err) {
			return entity.Game{}, apperror.ErrUserNotFound
		}

		return entity.Game{}, fmt.Errorf("cannot look up user by email: %w", err)
	}

	// An unverified address is indistinguishable from a missing one: no oracle for self-registered emails.
	if !record.EmailVerified {
		return entity.Game{}, apperror.ErrUserNotFound
	}

	var updated entity.Game

	err = s.repo.WithinTransaction(ctx, func(ctx context.Context, txRepo *GamesRepository) error {
		game, err := lockGame(ctx, txRepo, gameID, callerSub)
		if err != nil {
			return err
		}

		if entity.IsOwner(game, record.UID) {
			return apperror.ErrAlreadyOwner
		}

		if err := txRepo.AddOwner(ctx, gameID, record.UID); err != nil {
			return err
		}

		updated, err = txRepo.FindByID(ctx, gameID)

		return err
	})

	return updated, err
}

func (s *GamesService) RemoveOwner(ctx context.Context, gameID int, callerSub, targetSub string) (entity.Game, error) {
	var updated entity.Game

	err := s.repo.WithinTransaction(ctx, func(ctx context.Context, txRepo *GamesRepository) error {
		game, err := lockGame(ctx, txRepo, gameID, callerSub)
		if err != nil {
			return err
		}

		if !entity.IsOwner(game, targetSub) {
			return apperror.ErrGameNotFound
		}

		if len(game.Owners) <= 1 {
			return apperror.ErrLastOwner
		}

		if err := txRepo.RemoveOwner(ctx, gameID, targetSub); err != nil {
			return err
		}

		updated, err = txRepo.FindByID(ctx, gameID)

		return err
	})

	return updated, err
}

func (s *GamesService) AssignTables(ctx context.Context, gameID int, sub string) error {
	return s.repo.WithinTransaction(ctx, func(ctx context.Context, txRepo *GamesRepository) error {
		if _, err := lockGame(ctx, txRepo, gameID, sub); err != nil {
			return err
		}

		game, err := txRepo.FindByID(ctx, gameID)
		if err != nil {
			return err
		}

		if game.Status != entity.StatusSetup {
			return apperror.ErrGameNotEditable
		}

		if len(game.Teams) < game.TableSize {
			return apperror.ErrNotEnoughTeams
		}

		if err := txRepo.ResetGameTables(ctx, game.ID); err != nil {
			return fmt.Errorf("cannot reset game tables: %w", err)
		}

		teams := teamsMap(game)

		for i := range game.NumberOfRounds {
			tables, err := setup.AssignTables(setup.TeamSetup{Teams: teams, TeamSize: game.TeamSize, TableSize: game.TableSize}, time.Now().UnixNano()+int64(i))
			if err != nil {
				return apperror.ErrTableAssignment
			}

			round := entity.Round{
				RoundNumber: i + 1,
				GameID:      game.ID,
			}

			round, err = txRepo.CreateRound(ctx, &round)
			if err != nil {
				return fmt.Errorf("cannot create round: %w", err)
			}

			gameTables := make([]entity.GameTable, 0, len(tables))

			for tableNumber, players := range tables {
				gameTable := entity.GameTable{TableNumber: tableNumber + 1, RoundID: round.ID}
				for _, playerID := range players {
					gameTable.Players = append(gameTable.Players, &entity.Player{ID: playerID.ID})
				}

				gameTables = append(gameTables, gameTable)
			}

			err = txRepo.CreateGameTables(ctx, gameTables)
			if err != nil {
				return fmt.Errorf("cannot create game tables: %w", err)
			}
		}

		return nil
	})
}
