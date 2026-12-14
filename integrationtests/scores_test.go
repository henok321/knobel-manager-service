package integrationtests

import (
	"bytes"
	"database/sql"
	"net/http"
	"sync"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/stretchr/testify/assert"
)

func tableOneScores(t *testing.T, db *sql.DB) string {
	t.Helper()

	var scores string
	if err := db.QueryRowContext(t.Context(),
		"SELECT COALESCE(string_agg(player_id || ':' || score, ',' ORDER BY id), '') FROM scores WHERE table_id = 1").Scan(&scores); err != nil {
		t.Fatalf("failed to query scores: %v", err)
	}

	return scores
}

func TestScores(t *testing.T) {
	tests := map[string]testCase{
		"Add new score for game": {
			method:             "PUT",
			endpoint:           "/games/1/rounds/1/tables/1/scores",
			expectedStatusCode: http.StatusOK,
			requestBody:        `{"scores": [{"playerId":1,"score":6},{"playerId":5,"score":3},{"playerId":9,"score":2},{"playerId":13,"score":1}]}`,
			expectedBody:       readContentFromFile(t, "./test_data/game_update_score_response.json"),
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			setup: func(db *sql.DB) {
				executeSQLFile(t, db, "./test_data/games_setup_assigned.sql")
			},
		},
		"Update existing score for game": {
			method:             "PUT",
			endpoint:           "/games/1/rounds/1/tables/1/scores",
			expectedStatusCode: http.StatusOK,
			requestBody:        `{"scores": [{"playerId":1,"score":6},{"playerId":5,"score":3},{"playerId":9,"score":2},{"playerId":13,"score":1}]}`,
			expectedBody:       readContentFromFile(t, "./test_data/game_update_score_response.json"),
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			setup: func(db *sql.DB) {
				executeSQLFile(t, db, "./test_data/games_setup_assigned_with_scores.sql")
				executeSQLFile(t, db, "./test_data/reorder_heap.sql")
			},
		},
		"Update score not game owner": {
			method:             "PUT",
			endpoint:           "/games/1/rounds/1/tables/1/scores",
			expectedStatusCode: http.StatusNotFound,
			requestBody:        `{"scores": [{"playerId":1,"score":6},{"playerId":5,"score":3},{"playerId":9,"score":2},{"playerId":13,"score":1}]}`,
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-2"},
			setup: func(db *sql.DB) {
				executeSQLFile(t, db, "./test_data/games_setup_assigned.sql")
			},
		},
		"Update score game not found": {
			method:             "PUT",
			endpoint:           "/games/2/rounds/1/tables/1/scores",
			expectedStatusCode: http.StatusNotFound,
			expectedBody:       `{"error":"Round or table not found"}`,
			requestBody:        `{"scores": [{"playerId":1,"score":6},{"playerId":5,"score":3},{"playerId":9,"score":2},{"playerId":13,"score":1}]}`,
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			setup: func(db *sql.DB) {
				executeSQLFile(t, db, "./test_data/games_setup_assigned.sql")
			},
		},
		"Update score round not found": {
			method:             "PUT",
			endpoint:           "/games/1/rounds/2/tables/1/scores",
			expectedStatusCode: http.StatusNotFound,
			requestBody:        `{"scores": [{"playerId":1,"score":6},{"playerId":5,"score":3},{"playerId":9,"score":2},{"playerId":13,"score":1}]}`,
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			setup: func(db *sql.DB) {
				executeSQLFile(t, db, "./test_data/games_setup_assigned.sql")
			},
		},
		"Update score table not found": {
			method:             "PUT",
			endpoint:           "/games/1/rounds/1/tables/35/scores",
			expectedStatusCode: http.StatusNotFound,
			requestBody:        `{"scores": [{"playerId":1,"score":6},{"playerId":5,"score":3},{"playerId":9,"score":2},{"playerId":13,"score":1}]}`,
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			setup: func(db *sql.DB) {
				executeSQLFile(t, db, "./test_data/games_setup_assigned.sql")
			},
		},
		"Update score invalid gameId": {
			method:             "PUT",
			endpoint:           "/games/invalid/rounds/1/tables/1/scores",
			expectedStatusCode: http.StatusBadRequest,
			requestBody:        `{"scores": [{"playerId":1,"score":6},{"playerId":5,"score":3},{"playerId":9,"score":2},{"playerId":13,"score":1}]}`,
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			setup: func(db *sql.DB) {
				executeSQLFile(t, db, "./test_data/games_setup_assigned.sql")
			},
		},
		"Update score invalid roundNumber": {
			method:             "PUT",
			endpoint:           "/games/1/rounds/invalid/tables/1/scores",
			expectedStatusCode: http.StatusBadRequest,
			requestBody:        `{"scores": [{"playerId":1,"score":6},{"playerId":5,"score":3},{"playerId":9,"score":2},{"playerId":13,"score":1}]}`,
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			setup: func(db *sql.DB) {
				executeSQLFile(t, db, "./test_data/games_setup_assigned.sql")
			},
		},
		"Update score invalid tableNumber": {
			method:             "PUT",
			endpoint:           "/games/1/rounds/1/tables/invalid/scores",
			expectedStatusCode: http.StatusBadRequest,
			requestBody:        `{"scores": [{"playerId":1,"score":6},{"playerId":5,"score":3},{"playerId":9,"score":2},{"playerId":13,"score":1}]}`,
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			setup: func(db *sql.DB) {
				executeSQLFile(t, db, "./test_data/games_setup_assigned.sql")
			},
		},
		"Reject score for player not seated at the table (IDOR)": {
			method:             "PUT",
			endpoint:           "/games/1/rounds/1/tables/1/scores",
			expectedStatusCode: http.StatusBadRequest,
			// Player 17 exists but is seated at table 2, not table 1 (players 1, 5, 9, 13).
			requestBody:    `{"scores": [{"playerId":1,"score":6},{"playerId":5,"score":3},{"playerId":9,"score":2},{"playerId":17,"score":1}]}`,
			requestHeaders: map[string]string{"Authorization": "Bearer sub-1"},
			setup: func(db *sql.DB) {
				executeSQLFile(t, db, "./test_data/games_setup_assigned.sql")
			},
			assertions: func(t *testing.T, db *sql.DB) {
				t.Helper()
				var count int
				if err := db.QueryRowContext(t.Context(), "SELECT count(*) FROM scores WHERE player_id = 17").Scan(&count); err != nil {
					t.Fatalf("failed to query scores: %v", err)
				}
				assert.Equal(t, 0, count, "no score row may be written for a player not seated at the table")
			},
		},
		"Reject duplicate player id on a table without scores": {
			method:             "PUT",
			endpoint:           "/games/1/rounds/1/tables/1/scores",
			expectedStatusCode: http.StatusBadRequest,
			expectedBody:       `{"error":"Invalid score"}`,
			requestBody:        `{"scores": [{"playerId":1,"score":6},{"playerId":1,"score":3},{"playerId":9,"score":2},{"playerId":13,"score":1}]}`,
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			setup: func(db *sql.DB) {
				executeSQLFile(t, db, "./test_data/games_setup_assigned.sql")
			},
			assertions: func(t *testing.T, db *sql.DB) {
				t.Helper()
				assert.Zero(t, countRows(t, db, "SELECT COUNT(*) FROM scores"), "a rejected submission must write no score")
			},
		},
		"Reject duplicate player id on a table with scores": {
			method:             "PUT",
			endpoint:           "/games/1/rounds/1/tables/1/scores",
			expectedStatusCode: http.StatusBadRequest,
			expectedBody:       `{"error":"Invalid score"}`,
			// Player 13's stored score would be silently kept if the duplicate passed the seat check.
			requestBody:    `{"scores": [{"playerId":1,"score":6},{"playerId":1,"score":3},{"playerId":9,"score":2},{"playerId":13,"score":1}]}`,
			requestHeaders: map[string]string{"Authorization": "Bearer sub-1"},
			setup: func(db *sql.DB) {
				executeSQLFile(t, db, "./test_data/games_setup_assigned_with_scores.sql")
			},
			assertions: func(t *testing.T, db *sql.DB) {
				t.Helper()
				assert.Equal(t, "1:5,5:3,9:2,13:1", tableOneScores(t, db), "a rejected submission must leave the stored scores untouched")
			},
		},
		"Update score invalid request body": {
			method:             "PUT",
			endpoint:           "/games/1/rounds/1/tables/1/scores",
			expectedStatusCode: http.StatusBadRequest,
			requestBody:        `{"scores": [{"playerId":1,"score":"invalid"},{"playerId":5,"score":3},{"playerId":9,"score":2},{"playerId":13,"score":1}]}`,
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			setup: func(db *sql.DB) {
				executeSQLFile(t, db, "./test_data/games_setup_assigned.sql")
			},
		},
		"Update score before the game started": {
			method:             "PUT",
			endpoint:           "/games/1/rounds/1/tables/1/scores",
			requestBody:        `{"scores": [{"playerId":1,"score":6},{"playerId":5,"score":3},{"playerId":9,"score":2},{"playerId":13,"score":1}]}`,
			requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
			expectedStatusCode: http.StatusConflict,
			expectedBody:       `{"error":"Game is not in progress"}`,
			setup: func(db *sql.DB) {
				executeSQLFile(t, db, "./test_data/games_setup_with_tables.sql")
			},
			assertions: func(t *testing.T, db *sql.DB) {
				t.Helper()
				assert.Zero(t, countRows(t, db, "SELECT COUNT(*) FROM scores"), "no score may be written before the game starts")
			},
		},
	}

	dbConn := setupTestDatabase(t)

	db, err := sql.Open("pgx", dbConn)
	if err != nil {
		t.Fatalf("Failed to open database connection: %v", err)
	}

	defer func(db *sql.DB) {
		err := db.Close()
		if err != nil {
			t.Fatalf("Failed to close database connection: %v", err)
		}
	}(db)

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

func TestConcurrentScoreSubmission(t *testing.T) {
	dbConn := setupTestDatabase(t)

	db, err := sql.Open("pgx", dbConn)
	if err != nil {
		t.Fatalf("Failed to open database connection: %v", err)
	}
	defer db.Close()

	runGooseUp(t, db)

	server := setupTestServer(t)

	executeSQLFile(t, db, "./test_data/games_setup_assigned.sql")

	defer executeSQLFile(t, db, "./test_data/cleanup.sql")

	put := func(body string) int {
		request, err := http.NewRequestWithContext(t.Context(), http.MethodPut,
			server.URL+"/games/1/rounds/1/tables/1/scores", bytes.NewBufferString(body))
		if err != nil {
			t.Errorf("failed to create request: %v", err)
			return 0
		}

		request.Header.Set("Authorization", "Bearer sub-1")
		request.Header.Set("Content-Type", "application/json")

		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Errorf("failed to perform request: %v", err)
			return 0
		}
		defer response.Body.Close()

		return response.StatusCode
	}

	var (
		waitGroup sync.WaitGroup
		start     = make(chan struct{})
		statuses  = make([]int, 2)
	)

	const body = `{"scores": [{"playerId":1,"score":6},{"playerId":5,"score":3},{"playerId":9,"score":2},{"playerId":13,"score":1}]}`

	for i := range statuses {
		waitGroup.Add(1)

		go func(i int) {
			defer waitGroup.Done()
			<-start
			statuses[i] = put(body)
		}(i)
	}

	close(start)
	waitGroup.Wait()

	for _, status := range statuses {
		assert.Equal(t, http.StatusOK, status, "a double-clicked submission must not fail")
	}

	assert.Equal(t, 4, countRows(t, db, "SELECT COUNT(*) FROM scores"), "each seat must hold exactly one score")
	assert.Equal(t, "1:6,5:3,9:2,13:1", tableOneScores(t, db))
}

func TestScoreSubmissionHidesDatabaseErrorAsInternalError(t *testing.T) {
	dbConn := setupTestDatabase(t)

	db, err := sql.Open("pgx", dbConn)
	if err != nil {
		t.Fatalf("Failed to open database connection: %v", err)
	}
	defer db.Close()

	runGooseUp(t, db)

	server := setupTestServer(t)

	executeSQLFile(t, db, "./test_data/games_setup_assigned.sql")

	defer executeSQLFile(t, db, "./test_data/cleanup.sql")

	if _, err := db.ExecContext(t.Context(), "ALTER TABLE game_tables RENAME TO game_tables_unavailable"); err != nil {
		t.Fatalf("failed to hide the table: %v", err)
	}

	defer func() {
		if _, err := db.ExecContext(t.Context(), "ALTER TABLE game_tables_unavailable RENAME TO game_tables"); err != nil {
			t.Fatalf("failed to restore the table: %v", err)
		}
	}()

	newTestRequest(t, testCase{
		method:             "PUT",
		endpoint:           "/games/1/rounds/1/tables/1/scores",
		requestBody:        `{"scores": [{"playerId":1,"score":6},{"playerId":5,"score":3},{"playerId":9,"score":2},{"playerId":13,"score":1}]}`,
		requestHeaders:     map[string]string{"Authorization": "Bearer sub-1"},
		expectedStatusCode: http.StatusInternalServerError,
		expectedBody:       `{"error":"Internal server error"}`,
	}, server, db)
}
