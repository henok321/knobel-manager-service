package integrationtests

import (
	"database/sql"
	"fmt"
	"net/http"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestInputBounds(t *testing.T) {
	maxLengthName := strings.Repeat("a", 255)
	tooLongName := maxLengthName + "a"

	gameBody := func(name string, teamSize, tableSize, rounds int) string {
		return fmt.Sprintf(`{"name":%q,"teamSize":%d,"tableSize":%d,"numberOfRounds":%d}`, name, teamSize, tableSize, rounds)
	}

	withGame := func(db *sql.DB) {
		executeSQLFile(t, db, "./test_data/games_setup.sql")
	}

	tests := map[string]testCase{
		"Create game with minimum configuration": {
			method: http.MethodPost, endpoint: "/games",
			requestBody:        gameBody("A", 1, 1, 1),
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusCreated,
		},
		"Create game with maximum configuration": {
			method: http.MethodPost, endpoint: "/games",
			requestBody:        gameBody("A", 20, 20, 50),
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusCreated,
		},
		"Create game without a name": {
			method: http.MethodPost, endpoint: "/games",
			requestBody:        gameBody("", 4, 4, 2),
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusBadRequest,
		},
		"Create game with a name of maximum length": {
			method: http.MethodPost, endpoint: "/games",
			requestBody:        gameBody(maxLengthName, 4, 4, 2),
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusCreated,
		},
		"Create game with a name one over the maximum length": {
			method: http.MethodPost, endpoint: "/games",
			requestBody:        gameBody(tooLongName, 4, 4, 2),
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusBadRequest,
		},
		"Create game with a NUL byte in the name": {
			method: http.MethodPost, endpoint: "/games",
			requestBody:        `{"name":"a\u0000b","teamSize":4,"tableSize":4,"numberOfRounds":2}`,
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusBadRequest,
		},
		"Create game with zero team size": {
			method: http.MethodPost, endpoint: "/games",
			requestBody:        gameBody("A", 0, 4, 2),
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusBadRequest,
		},
		"Create game with negative team size": {
			method: http.MethodPost, endpoint: "/games",
			requestBody:        gameBody("A", -1, 4, 2),
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusBadRequest,
		},
		"Create game with team size over the maximum": {
			method: http.MethodPost, endpoint: "/games",
			requestBody:        gameBody("A", 21, 4, 2),
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusBadRequest,
		},
		"Create game with zero table size": {
			method: http.MethodPost, endpoint: "/games",
			requestBody:        gameBody("A", 4, 0, 2),
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusBadRequest,
		},
		"Create game with negative table size": {
			method: http.MethodPost, endpoint: "/games",
			requestBody:        gameBody("A", 4, -1, 2),
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusBadRequest,
		},
		"Create game with table size over the maximum": {
			method: http.MethodPost, endpoint: "/games",
			requestBody:        gameBody("A", 4, 21, 2),
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusBadRequest,
		},
		"Create game with zero rounds": {
			method: http.MethodPost, endpoint: "/games",
			requestBody:        gameBody("A", 4, 4, 0),
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusBadRequest,
		},
		"Create game with negative rounds": {
			method: http.MethodPost, endpoint: "/games",
			requestBody:        gameBody("A", 4, 4, -1),
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusBadRequest,
		},
		"Create game with rounds over the maximum": {
			method: http.MethodPost, endpoint: "/games",
			requestBody:        gameBody("A", 4, 4, 51),
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusBadRequest,
		},
		"Update game with minimum configuration": {
			method: http.MethodPut, endpoint: "/games/1", setup: withGame,
			requestBody:        gameBody("A", 1, 1, 1),
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusOK,
		},
		"Update game with maximum configuration": {
			method: http.MethodPut, endpoint: "/games/1", setup: withGame,
			requestBody:        gameBody(maxLengthName, 20, 20, 50),
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusOK,
		},
		"Update game without a name": {
			method: http.MethodPut, endpoint: "/games/1", setup: withGame,
			requestBody:        gameBody("", 4, 4, 2),
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusBadRequest,
		},
		"Update game with a name one over the maximum length": {
			method: http.MethodPut, endpoint: "/games/1", setup: withGame,
			requestBody:        gameBody(tooLongName, 4, 4, 2),
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusBadRequest,
		},
		"Update game with negative team size": {
			method: http.MethodPut, endpoint: "/games/1", setup: withGame,
			requestBody:        gameBody("A", -1, 4, 2),
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusBadRequest,
		},
		"Update game with team size over the maximum": {
			method: http.MethodPut, endpoint: "/games/1", setup: withGame,
			requestBody:        gameBody("A", 21, 4, 2),
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusBadRequest,
		},
		"Update game with negative table size": {
			method: http.MethodPut, endpoint: "/games/1", setup: withGame,
			requestBody:        gameBody("A", 4, -1, 2),
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusBadRequest,
		},
		"Update game with table size over the maximum": {
			method: http.MethodPut, endpoint: "/games/1", setup: withGame,
			requestBody:        gameBody("A", 4, 21, 2),
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusBadRequest,
		},
		"Update game with negative rounds": {
			method: http.MethodPut, endpoint: "/games/1", setup: withGame,
			requestBody:        gameBody("A", 4, 4, -1),
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusBadRequest,
		},
		"Update game with rounds over the maximum": {
			method: http.MethodPut, endpoint: "/games/1", setup: withGame,
			requestBody:        gameBody("A", 4, 4, 2000000000),
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusBadRequest,
		},
		"Create team with a name one over the maximum length": {
			method: http.MethodPost, endpoint: "/games/1/teams", setup: withGame,
			requestBody:        fmt.Sprintf(`{"name":%q}`, tooLongName),
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusBadRequest,
		},
		"Create team with a name of maximum length": {
			method: http.MethodPost, endpoint: "/games/1/teams", setup: withGame,
			requestBody:        fmt.Sprintf(`{"name":%q}`, maxLengthName),
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusCreated,
		},
		"Create team with a player name one over the maximum length": {
			method: http.MethodPost, endpoint: "/games/1/teams", setup: withGame,
			requestBody:        fmt.Sprintf(`{"name":"Team 1","players":[{"name":%q}]}`, tooLongName),
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusBadRequest,
		},
		"Update team with a name one over the maximum length": {
			method: http.MethodPut, endpoint: "/games/1/teams/1",
			setup: func(db *sql.DB) {
				executeSQLFile(t, db, "./test_data/games_setup_with_team.sql")
			},
			requestBody:        fmt.Sprintf(`{"name":%q}`, tooLongName),
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusBadRequest,
		},
		"Create player with a name one over the maximum length": {
			method: http.MethodPost, endpoint: "/games/1/teams/1/players",
			setup: func(db *sql.DB) {
				executeSQLFile(t, db, "./test_data/games_setup_with_team.sql")
			},
			requestBody:        fmt.Sprintf(`{"name":%q}`, tooLongName),
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusBadRequest,
		},
		"Update player with a name one over the maximum length": {
			method: http.MethodPut, endpoint: "/games/1/teams/1/players/1",
			setup: func(db *sql.DB) {
				executeSQLFile(t, db, "./test_data/games_setup_with_team_player.sql")
			},
			requestBody:        fmt.Sprintf(`{"name":%q}`, tooLongName),
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusBadRequest,
		},
		"Update score at the int32 maximum": {
			method: http.MethodPut, endpoint: "/games/1/rounds/1/tables/1/scores",
			setup: func(db *sql.DB) {
				executeSQLFile(t, db, "./test_data/games_setup_assigned.sql")
			},
			requestBody:        scoreBody(2147483647),
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusOK,
		},
		"Update score at the int32 minimum": {
			method: http.MethodPut, endpoint: "/games/1/rounds/1/tables/1/scores",
			setup: func(db *sql.DB) {
				executeSQLFile(t, db, "./test_data/games_setup_assigned.sql")
			},
			requestBody:        scoreBody(-2147483648),
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusOK,
		},
		"Update score over the int32 maximum": {
			method: http.MethodPut, endpoint: "/games/1/rounds/1/tables/1/scores",
			setup: func(db *sql.DB) {
				executeSQLFile(t, db, "./test_data/games_setup_assigned.sql")
			},
			requestBody:        scoreBody(2147483648),
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusBadRequest,
			expectedBody:       `{"error":"Invalid score"}`,
		},
		"Update score under the int32 minimum": {
			method: http.MethodPut, endpoint: "/games/1/rounds/1/tables/1/scores",
			setup: func(db *sql.DB) {
				executeSQLFile(t, db, "./test_data/games_setup_assigned.sql")
			},
			requestBody:        scoreBody(-2147483649),
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusBadRequest,
			expectedBody:       `{"error":"Invalid score"}`,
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

func scoreBody(points int) string {
	return fmt.Sprintf(`{"scores":[{"playerId":1,"score":%d},{"playerId":5,"score":3},{"playerId":9,"score":2},{"playerId":13,"score":1}]}`, points)
}
