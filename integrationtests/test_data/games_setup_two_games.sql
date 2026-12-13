INSERT INTO games (
    id, game_name, team_size, table_size, number_of_rounds, status
)
VALUES (1, 'Game 1', 4, 4, 2, 'setup'),
(2, 'Game 2', 4, 4, 2, 'setup');

INSERT INTO game_owners (game_id, owner_sub)
VALUES (1, 'sub-1'), (2, 'sub-1');

INSERT INTO teams (game_id, id, team_name)
VALUES (1, 1, 'Team 1'),
(2, 2, 'Team 2');

INSERT INTO players (id, player_name, team_id)
VALUES (1, 'Player 1', 1);
