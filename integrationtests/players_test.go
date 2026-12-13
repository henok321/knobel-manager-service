package integrationtests

import (
	"bytes"
	"database/sql"
	"net/http"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/stretchr/testify/assert"
)

func TestPlayers(t *testing.T) {
	tests := map[string]testCase{
		"Create player": {
			method:             "POST",
			endpoint:           "/games/1/teams/1/players",
			requestBody:        `{"name":"Player 1"}`,
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusCreated,
			expectedBody:       `{"player": {"id":1,"name":"Player 1", "teamId":1}}`,
			expectedHeaders:    map[string]string{"Location": "/games/1/teams/1/players/1"},
			setup: func(db *sql.DB) {
				executeSQLFile(t, db, "./test_data/games_setup_with_team.sql")
			},
		},
		"Create player with a game the team does not belong to": {
			method:             "POST",
			endpoint:           "/games/2/teams/1/players",
			requestBody:        `{"name":"Player 2"}`,
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusNotFound,
			expectedBody:       `{"error":"Team not found"}`,
			setup: func(db *sql.DB) {
				executeSQLFile(t, db, "./test_data/games_setup_two_games.sql")
			},
			assertions: func(t *testing.T, db *sql.DB) {
				t.Helper()
				assert.Equal(t, 1, countRows(t, db, "SELECT COUNT(*) FROM players"), "player must not be created")
			},
		},
		"Create player with a team of another game": {
			method:             "POST",
			endpoint:           "/games/1/teams/2/players",
			requestBody:        `{"name":"Player 2"}`,
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusNotFound,
			expectedBody:       `{"error":"Team not found"}`,
			setup: func(db *sql.DB) {
				executeSQLFile(t, db, "./test_data/games_setup_two_games.sql")
			},
			assertions: func(t *testing.T, db *sql.DB) {
				t.Helper()
				assert.Equal(t, 1, countRows(t, db, "SELECT COUNT(*) FROM players"), "player must not be created")
			},
		},
		"Create player in a full team": {
			method:             "POST",
			endpoint:           "/games/1/teams/1/players",
			requestBody:        `{"name":"Player 5"}`,
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusBadRequest,
			expectedBody:       `{"error":"Invalid team size"}`,
			setup: func(db *sql.DB) {
				executeSQLFile(t, db, "./test_data/games_setup_team_full.sql")
			},
			assertions: func(t *testing.T, db *sql.DB) {
				t.Helper()
				assert.Equal(t, 4, countRows(t, db, "SELECT COUNT(*) FROM players"), "player must not be created")
			},
		},
		"Create player invalid body": {
			method:             "POST",
			endpoint:           "/games/1/teams/1/players",
			requestBody:        `{"invalid":"Player 1"}`,
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusBadRequest,
			setup: func(db *sql.DB) {
				executeSQLFile(t, db, "./test_data/games_setup_with_team.sql")
			},
		},
		"Create player not found": {
			method:             "POST",
			endpoint:           "/games/1/teams/1/players",
			requestBody:        `{"name":"Player 1"}`,
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusNotFound,
			setup: func(db *sql.DB) {
				executeSQLFile(t, db, "./test_data/games_setup.sql")
			},
		},
		"Create player not the owner": {
			method:             "POST",
			endpoint:           "/games/1/teams/1/players",
			requestBody:        `{"name":"Player 1"}`,
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-2"},
			expectedStatusCode: http.StatusForbidden,
			setup: func(db *sql.DB) {
				executeSQLFile(t, db, "./test_data/games_setup_with_team.sql")
			},
		},
		"Update player": {
			method:             "PUT",
			endpoint:           "/games/1/teams/1/players/1",
			requestBody:        `{"name":"Player 1 Updated"}`,
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusOK,
			expectedBody:       `{"player": {"id":1,"name":"Player 1 Updated","teamId": 1}}`,
			setup: func(db *sql.DB) {
				executeSQLFile(t, db, "./test_data/games_setup_with_team_player.sql")
			},
		},
		"Update player not found": {
			method:             "PUT",
			endpoint:           "/games/1/teams/1/players/1",
			requestBody:        `{"name":"Player 1 Updated"}`,
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusNotFound,
			setup: func(db *sql.DB) {
				executeSQLFile(t, db, "./test_data/games_setup_with_team.sql")
			},
		},
		"Update player with a game the team does not belong to": {
			method:             "PUT",
			endpoint:           "/games/2/teams/1/players/1",
			requestBody:        `{"name":"Player 1 Updated"}`,
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusNotFound,
			expectedBody:       `{"error":"Player not found"}`,
			setup: func(db *sql.DB) {
				executeSQLFile(t, db, "./test_data/games_setup_two_games.sql")
			},
			assertions: func(t *testing.T, db *sql.DB) {
				t.Helper()
				assert.Equal(t, 1, countRows(t, db, "SELECT COUNT(*) FROM players WHERE player_name = 'Player 1'"), "player must not be renamed")
			},
		},
		"Update player with a team that does not own the player": {
			method:             "PUT",
			endpoint:           "/games/1/teams/2/players/1",
			requestBody:        `{"name":"Player 1 Updated"}`,
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusNotFound,
			expectedBody:       `{"error":"Player not found"}`,
			setup: func(db *sql.DB) {
				executeSQLFile(t, db, "./test_data/games_setup_two_games.sql")
			},
			assertions: func(t *testing.T, db *sql.DB) {
				t.Helper()
				assert.Equal(t, 1, countRows(t, db, "SELECT COUNT(*) FROM players WHERE player_name = 'Player 1'"), "player must not be renamed")
			},
		},
		"Update player in a running game": {
			method:             "PUT",
			endpoint:           "/games/1/teams/1/players/1",
			requestBody:        `{"name":"Player 1 Updated"}`,
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusOK,
			expectedBody:       `{"player": {"id":1,"name":"Player 1 Updated","teamId": 1}}`,
			setup: func(db *sql.DB) {
				executeSQLFile(t, db, "./test_data/games_setup_assigned.sql")
			},
			assertions: assertTablesAssigned,
		},
		"Update player forbidden": {
			method:             "PUT",
			endpoint:           "/games/1/teams/1/players/1",
			requestBody:        `{"name":"Player 1 Updated"}`,
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-2"},
			expectedStatusCode: http.StatusForbidden,
			setup: func(db *sql.DB) {
				executeSQLFile(t, db, "./test_data/games_setup_with_team_player.sql")
			},
		},
		"Delete player": {
			method:             "DELETE",
			endpoint:           "/games/1/teams/1/players/1",
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusNoContent,
			setup: func(db *sql.DB) {
				executeSQLFile(t, db, "./test_data/games_setup_with_team_player.sql")
			},
		},
		"Delete player not found": {
			method:             "DELETE",
			endpoint:           "/games/1/teams/1/players/1",
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusNotFound,
			setup: func(db *sql.DB) {
				executeSQLFile(t, db, "./test_data/games_setup_with_team.sql")
			},
		},
		"Delete player with a game the team does not belong to": {
			method:             "DELETE",
			endpoint:           "/games/2/teams/1/players/1",
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusNotFound,
			expectedBody:       `{"error":"Player not found"}`,
			setup: func(db *sql.DB) {
				executeSQLFile(t, db, "./test_data/games_setup_two_games.sql")
			},
			assertions: func(t *testing.T, db *sql.DB) {
				t.Helper()
				assert.Equal(t, 1, countRows(t, db, "SELECT COUNT(*) FROM players WHERE id = 1"), "player must not be deleted")
			},
		},
		"Delete player with a team that does not own the player": {
			method:             "DELETE",
			endpoint:           "/games/1/teams/2/players/1",
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusNotFound,
			expectedBody:       `{"error":"Player not found"}`,
			setup: func(db *sql.DB) {
				executeSQLFile(t, db, "./test_data/games_setup_two_games.sql")
			},
			assertions: func(t *testing.T, db *sql.DB) {
				t.Helper()
				assert.Equal(t, 1, countRows(t, db, "SELECT COUNT(*) FROM players WHERE id = 1"), "player must not be deleted")
			},
		},
		"Delete player forbidden": {
			method:             "DELETE",
			endpoint:           "/games/1/teams/1/players/1",
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-2"},
			expectedStatusCode: http.StatusForbidden,
			setup: func(db *sql.DB) {
				executeSQLFile(t, db, "./test_data/games_setup_with_team_player.sql")
			},
			assertions: func(t *testing.T, db *sql.DB) {
				t.Helper()

				assert.Equal(t, 1, countRows(t, db, "SELECT COUNT(*) FROM players WHERE id = 1"),
					"player must not be deleted by a non-owner")
			},
		},
		"Create player while the tables are assigned": {
			method:             "POST",
			endpoint:           "/games/1/teams/1/players",
			requestBody:        `{"name":"Player 33"}`,
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusConflict,
			expectedBody:       `{"error":"Game setup already assigned, reset the setup first"}`,
			setup: func(db *sql.DB) {
				executeSQLFile(t, db, "./test_data/games_setup_with_tables.sql")
				advanceSequences(t, db)
			},
			assertions: func(t *testing.T, db *sql.DB) {
				t.Helper()
				assert.Equal(t, 32, countRows(t, db, "SELECT COUNT(*) FROM players"), "player must not be created")
				assertTablesAssigned(t, db)
			},
		},
		"Create player in a running game": {
			method:             "POST",
			endpoint:           "/games/1/teams/1/players",
			requestBody:        `{"name":"Player 33"}`,
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusConflict,
			expectedBody:       `{"error":"Game is not editable"}`,
			setup: func(db *sql.DB) {
				executeSQLFile(t, db, "./test_data/games_setup_assigned.sql")
				advanceSequences(t, db)
			},
			assertions: func(t *testing.T, db *sql.DB) {
				t.Helper()
				assert.Equal(t, 32, countRows(t, db, "SELECT COUNT(*) FROM players"), "player must not be created")
				assertTablesAssigned(t, db)
			},
		},
		"Delete player while the tables are assigned": {
			method:             "DELETE",
			endpoint:           "/games/1/teams/1/players/1",
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusConflict,
			expectedBody:       `{"error":"Game setup already assigned, reset the setup first"}`,
			setup: func(db *sql.DB) {
				executeSQLFile(t, db, "./test_data/games_setup_with_tables.sql")
			},
			assertions: func(t *testing.T, db *sql.DB) {
				t.Helper()
				assert.Equal(t, 32, countRows(t, db, "SELECT COUNT(*) FROM players"), "player must not be deleted")
				assertTablesAssigned(t, db)
			},
		},
		"Delete player in a running game": {
			method:             "DELETE",
			endpoint:           "/games/1/teams/1/players/1",
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusConflict,
			expectedBody:       `{"error":"Game is not editable"}`,
			setup: func(db *sql.DB) {
				executeSQLFile(t, db, "./test_data/games_setup_assigned.sql")
			},
			assertions: func(t *testing.T, db *sql.DB) {
				t.Helper()
				assert.Equal(t, 32, countRows(t, db, "SELECT COUNT(*) FROM players"), "player must not be deleted")
				assertTablesAssigned(t, db)
			},
		},
	}

	dbConn := setupTestDatabase(t)

	db, err := sql.Open("pgx", dbConn)
	if err != nil {
		t.Fatalf("Failed to open database connection: %v", err)
	}

	defer db.Close()

	runGooseUp(t, db)

	server := setupTestServer(t)

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if tc.setup != nil {
				tc.setup(db)
			}

			defer executeSQLFile(t, db, "./test_data/cleanup.sql")
			newTestRequest(t, tc, server, db)
		})
	}
}

func TestCreatePlayerInADeletedTeam(t *testing.T) {
	dbConn := setupTestDatabase(t)

	db, err := sql.Open("pgx", dbConn)
	if err != nil {
		t.Fatalf("Failed to open database connection: %v", err)
	}

	defer db.Close()

	runGooseUp(t, db)

	server := setupTestServer(t)

	executeSQLFile(t, db, "./test_data/games_setup_with_team.sql")

	defer executeSQLFile(t, db, "./test_data/cleanup.sql")

	tx, err := db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatalf("Failed to begin transaction: %v", err)
	}

	var gameID int
	if err := tx.QueryRowContext(t.Context(), "SELECT id FROM games WHERE id = 1 FOR UPDATE").Scan(&gameID); err != nil {
		t.Fatalf("Failed to lock the game: %v", err)
	}

	statusCodes := make(chan int, 1)

	go func() {
		body := bytes.NewBufferString(`{"name":"Player 9"}`)

		request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, server.URL+"/games/1/teams/1/players", body)
		if err != nil {
			t.Errorf("failed to create request: %v", err)
			statusCodes <- 0

			return
		}

		request.Header.Set("Authorization", "Bearer sub-1")
		request.Header.Set("Content-Type", "application/json")

		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Errorf("failed to perform request: %v", err)
			statusCodes <- 0

			return
		}

		defer response.Body.Close()

		statusCodes <- response.StatusCode
	}()

	waitForBlockedRequest(t, db)

	if _, err := tx.ExecContext(t.Context(), "DELETE FROM teams WHERE id = 1"); err != nil {
		t.Fatalf("Failed to delete the team: %v", err)
	}

	if err := tx.Commit(); err != nil {
		t.Fatalf("Failed to commit the transaction: %v", err)
	}

	assert.Equal(t, http.StatusNotFound, <-statusCodes, "a player in a team that is gone must be a 404")
	assert.Zero(t, countRows(t, db, "SELECT COUNT(*) FROM players"))
}

func waitForBlockedRequest(t *testing.T, db *sql.DB) {
	t.Helper()

	deadline := time.Now().Add(10 * time.Second)

	for time.Now().Before(deadline) {
		if countRows(t, db, "SELECT COUNT(*) FROM pg_locks WHERE NOT granted") > 0 {
			return
		}

		time.Sleep(10 * time.Millisecond)
	}

	t.Fatal("the request never reached the game row lock")
}
