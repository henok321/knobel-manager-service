package game

import (
	"context"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/henok321/knobel-manager-service/pkg/entity"
)

type GamesRepository struct {
	db *gorm.DB
}

func NewGamesRepository(db *gorm.DB) *GamesRepository {
	return &GamesRepository{db}
}

func orderBy(column string) func(*gorm.DB) *gorm.DB {
	return func(db *gorm.DB) *gorm.DB { return db.Order(column) }
}

func withRelations(db *gorm.DB) *gorm.DB {
	return db.
		Preload("Owners", orderBy("owner_sub")).
		Preload("Teams", orderBy("id")).
		Preload("Teams.Players", orderBy("id")).
		Preload("Rounds", orderBy("round_number")).
		Preload("Rounds.Tables", orderBy("table_number")).
		Preload("Rounds.Tables.Players", orderBy("players.id")).
		Preload("Rounds.Tables.Scores", orderBy("id"))
}

func (r *GamesRepository) FindAllByOwner(ctx context.Context, sub string) ([]entity.Game, error) {
	var games []entity.Game

	err := withRelations(r.db.WithContext(ctx)).
		Where("EXISTS (SELECT 1 FROM game_owners go WHERE go.game_id = games.id AND go.owner_sub = ?) OR EXISTS (SELECT 1 FROM super_admins WHERE sub = ?)", sub, sub).
		Order("games.id").
		Find(&games).Error
	if err != nil {
		return nil, err
	}

	return games, nil
}

func (r *GamesRepository) FindByID(ctx context.Context, id int) (entity.Game, error) {
	var game entity.Game

	err := withRelations(r.db.WithContext(ctx)).
		Where("games.id = ?", id).
		First(&game).Error
	if err != nil {
		return entity.Game{}, err
	}

	return game, nil
}

func (r *GamesRepository) LockGame(ctx context.Context, gameID int) (entity.Game, error) {
	var game entity.Game

	err := r.db.WithContext(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Preload("Owners", orderBy("owner_sub")).
		First(&game, gameID).Error
	if err != nil {
		return entity.Game{}, err
	}

	return game, nil
}

type Counts struct {
	Rounds  int
	Players int
	Scores  int
}

func (r *GamesRepository) CountRelated(ctx context.Context, gameID int) (Counts, error) {
	var counts Counts

	err := r.db.WithContext(ctx).Raw(`SELECT
			(SELECT COUNT(*) FROM rounds WHERE game_id = ?) AS rounds,
			(SELECT COUNT(*) FROM players p JOIN teams t ON t.id = p.team_id WHERE t.game_id = ?) AS players,
			(SELECT COUNT(*) FROM scores s
				JOIN game_tables gt ON gt.id = s.table_id
				JOIN rounds r ON r.id = gt.round_id WHERE r.game_id = ?) AS scores`,
		gameID, gameID, gameID).Scan(&counts).Error

	return counts, err
}

func (r *GamesRepository) CreateGame(ctx context.Context, game *entity.Game) (entity.Game, error) {
	if err := r.db.WithContext(ctx).Save(game).Error; err != nil {
		return entity.Game{}, err
	}

	return r.reloadGame(ctx, game.ID)
}

// UpdateGame writes the game row alone: Save would upsert the whole preloaded tree.
func (r *GamesRepository) UpdateGame(ctx context.Context, game *entity.Game) (entity.Game, error) {
	if err := r.db.WithContext(ctx).Omit(clause.Associations).Save(game).Error; err != nil {
		return entity.Game{}, err
	}

	return r.reloadGame(ctx, game.ID)
}

func (r *GamesRepository) reloadGame(ctx context.Context, id int) (entity.Game, error) {
	var savedGame entity.Game
	if err := r.db.WithContext(ctx).Preload("Owners", orderBy("owner_sub")).First(&savedGame, id).Error; err != nil {
		return entity.Game{}, err
	}

	return savedGame, nil
}

func (r *GamesRepository) DeleteGame(ctx context.Context, id int) error {
	return r.db.WithContext(ctx).Delete(&entity.Game{}, id).Error
}

func (r *GamesRepository) AddOwner(ctx context.Context, gameID int, sub string) error {
	return r.db.WithContext(ctx).Create(&entity.GameOwner{GameID: gameID, OwnerSub: sub}).Error
}

func (r *GamesRepository) RemoveOwner(ctx context.Context, gameID int, sub string) error {
	return r.db.WithContext(ctx).
		Where("game_id = ? AND owner_sub = ?", gameID, sub).
		Delete(&entity.GameOwner{}).Error
}

func (r *GamesRepository) CreateRound(ctx context.Context, round *entity.Round) (entity.Round, error) {
	err := r.db.WithContext(ctx).Save(round).Error
	if err != nil {
		return entity.Round{}, err
	}

	return *round, nil
}

func (r *GamesRepository) CreateGameTables(ctx context.Context, gameTables []entity.GameTable) error {
	return r.db.WithContext(ctx).Save(gameTables).Error
}

func (r *GamesRepository) ResetGameTables(ctx context.Context, gameID int) error {
	var roundIDs []int
	if err := r.db.WithContext(ctx).Model(&entity.Round{}).Where("game_id = ?", gameID).Pluck("id", &roundIDs).Error; err != nil {
		return err
	}

	if len(roundIDs) > 0 {
		var tableIDs []int
		if err := r.db.WithContext(ctx).Model(&entity.GameTable{}).Where("round_id IN ?", roundIDs).Pluck("id", &tableIDs).Error; err != nil {
			return err
		}

		if len(tableIDs) > 0 {
			if err := r.db.WithContext(ctx).Where("table_id IN ?", tableIDs).Delete(&entity.Score{}).Error; err != nil {
				return err
			}

			if err := r.db.WithContext(ctx).Where("game_table_id IN ?", tableIDs).Delete(&entity.TablePlayer{}).Error; err != nil {
				return err
			}
		}

		if err := r.db.WithContext(ctx).Where("round_id IN ?", roundIDs).Delete(&entity.GameTable{}).Error; err != nil {
			return err
		}
	}

	if err := r.db.WithContext(ctx).Where("game_id = ?", gameID).Delete(&entity.Round{}).Error; err != nil {
		return err
	}

	return nil
}

func (r *GamesRepository) WithinTransaction(ctx context.Context, operation func(ctx context.Context, txRepo *GamesRepository) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txRepo := &GamesRepository{db: tx}
		return operation(ctx, txRepo)
	})
}

func (r *GamesRepository) Exists(ctx context.Context, gameID int) (bool, error) {
	var count int64

	err := r.db.WithContext(ctx).Model(&entity.Game{}).Where("id = ?", gameID).Count(&count).Error

	return count > 0, err
}

func (r *GamesRepository) IsSuperAdmin(ctx context.Context, sub string) (bool, error) {
	var count int64

	err := r.db.WithContext(ctx).Model(&entity.SuperAdmin{}).
		Where("sub = ?", sub).
		Count(&count).Error

	return count > 0, err
}

func (r *GamesRepository) IsOwner(ctx context.Context, gameID int, sub string) (bool, error) {
	var count int64

	err := r.db.WithContext(ctx).Model(&entity.GameOwner{}).
		Where("game_id = ? AND owner_sub = ?", gameID, sub).
		Count(&count).Error

	return count > 0, err
}
