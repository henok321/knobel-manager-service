# Full repository review (2026-12-13)

Review of the whole repo at `74b67c3` covering security, architecture, performance, code style and best practices. Three independent review passes; the top findings were re-checked against the code. All 20 findings were fixed on branch `fix/review-findings`, one commit per finding; the commit messages name the change. The items under "Left out" remain open.

**Assumed load:** hobby tournaments, a few concurrent organisers, 10–50 teams of 4–5, a few rounds, single instance + Postgres on a VPS.

**Verdict:** solid base — clean layering, everything authorized, parameterized SQL, good locking design for setup. No critical issues. The real problems are in **score submission** (outside the lock, weak validation) and **missing input bounds**. Fix 1–5 first.

## Must fix

### 1. Score writes bypass the game row lock (`pkg/table/service.go:22-80`)

`UpdateScore` reads the status and saves without `LockGame`. A concurrent `PUT status=setup` can count 0 scores, commit, and the score insert still lands → a `setup` game with scores, which the next `DELETE /setup` wipes. Same race lets scores change after `completed`. A double-click on submit makes two INSERTs → unmapped unique violation → 500.

**Fix:** run it in `WithinTransaction` + `LockGame(gameID)`, check status on the locked row (drops the separate `GameStatus` query and its unreachable `ErrGameNotFound` branch). Add a concurrency test.

### 2. Duplicate `playerId` in one score request is accepted (`pkg/table/service.go:56-71`)

Seats 1,5,9,13 with body `[1,1,5,9]` passes the length check. First entry → 500 on the unique index; on correction → 200 while player 13's old score silently stays.

**Fix:** `delete(seatedPlayers, s.PlayerId)` after the seated check. One line + test.

### 3. A team without players skips the setup check (`pkg/game/service.go:197-207`)

`teamsMap` only creates an entry while iterating players, so an empty team (players are optional on create) is invisible to `IsAssignable`. `POST /setup` → 204, game starts with that team seated nowhere.

**Fix:** `teams[team.ID] = make([]int, 0, len(team.Players))` before the inner loop. Add an integration case.

### 4. No bounds on numeric/string input (`openapi/openapi.yaml`, `api/handlers/games_handler.go:128,162`)

Only `0` is rejected. `numberOfRounds: 2000000000` + one team + `POST /setup` runs billions of INSERTs in one transaction holding the row lock and a pool connection; 25 of those exhaust the pool (`SetMaxOpenConns(25)`). Negative sizes pass too (empty game can go `in_progress`→`completed`). Names >255 chars and scores >int32 surface as 500.

**Fix:** `minimum`/`maximum` in the spec (e.g. rounds 1–50, team/table size 1–20), `maxLength: 255` on names, int32 bounds on `score`; regenerate and enforce in the service.

### 5. `UpdateGame` saves the whole preloaded tree (`pkg/game/service.go:88,121` → `pkg/game/repository.go:98`)

`FindByID` preloads everything; `Save` upserts every association. Renaming a 50-team game writes ~2,250 rows (scores twice) under the lock, fires as many audit triggers, and row-locks scores in an order that can deadlock (40P01 → 500) against a concurrent score submit. AGENTS.md already forbids this pattern for team/player renames.

**Fix:** `Omit(clause.Associations).Save(game)` on the update path (keep plain `Save` for create, which needs the `Owners` cascade).

## Should fix

### 6. Renovate auto-merges everything, actions pinned by tag, auto-deploy with root SSH (`.github/renovate.json`, `.github/workflows/pipeline.yml`)

`automerge: true` + `at any time` for actions, gomod, docker, pre-commit; all `uses:` are movable tags. A re-tagged action or malicious patch release goes to prod without a human, in the job holding `VPS_SSH_KEY`, `DB_PASSWORD`, `FIREBASE_SECRET` (tj-actions pattern).

**Fix:** `helpers:pinGitHubActionDigests` + `minimumReleaseAge: "3 days"`, or no automerge for `github-actions`/`gomod`.

### 7. `AddOwner`: email enumeration, unverified emails, all errors → "not found" (`pkg/game/service.go:217-226`)

Anyone can create their own game and probe `POST /owners`: 422 = no account, 200 = account exists (plus their UID, and the game appears in the victim's list). `EmailVerified` is never checked — if Firebase self sign-up is enabled, pre-registering an organiser's likely address yields co-ownership. Any Firebase error (outage, quota) becomes 422 "No user found".

**Fix:** reject `!record.EmailVerified`; map only `auth.IsUserNotFound(err)` to `ErrUserNotFound`, wrap the rest. Check whether self sign-up is needed.

### 8. Player endpoints ignore `gameID`/`teamID` from the path (`api/handlers/players_handler.go:22,52,81`, `pkg/player/service.go`)

`POST /games/999/teams/3/players` creates the player in team 3's real game and returns `Location: /games/999/…`. No privilege gain (ownership is checked on the real game), but teams do validate this and players don't.

**Fix:** pass both IDs to the service, 404 on mismatch.

### 9. `CreatePlayer` doesn't enforce `TeamSize` (`pkg/player/service.go:38-49` vs `pkg/team/service.go:36`)

A 5th player on a team of 4 is accepted and only fails later as a generic 409 "Cannot assign players to tables".

**Fix:** count inside the `WithinSetup` callback, return `ErrTeamSizeNotAllowed`.

### 10. Score lookup maps every error to 404, and the business logic sits in the handler (`pkg/table/service.go:23-26`, `api/handlers/tables_handler.go:60-102`)

A DB outage on `FindTable` returns 404. `TablesHandler` does the round/table lookup itself on a fully loaded game and hand-writes 404 messages instead of `respondError`.

**Fix:** map only `gorm.ErrRecordNotFound`; move the lookup into `TablesService`, use `respondError`.

### 11. Auth checked before the lock (TOCTOU) (`pkg/game/service.go:209` `DeleteGame`, `pkg/team/service.go:67`, `pkg/player/service.go:27,54`)

An owner removed concurrently can still delete the game; a team deleted between lookup and `CreatePlayer` gives an FK 500. Contradicts AGENTS.md ("every path that mutates … takes the game row lock").

**Fix:** route these through `lockGame` / re-read inside `WithinSetup`.

### 12. `go mod tidy` in the Docker build (`Dockerfile:24-25`)

Runs without `integrationtests/`, needs network, can resolve versions not in the reviewed `go.sum`, and hides an untidy `go.mod`.

**Fix:** delete the step.

### 13. Mutable `main` image tag on deploy (`deploy/deploy.yml:15`)

Two racing builds can leave the older image on `main`; the newer commit's deploy then runs old code.

**Fix:** deploy `main-${short_sha}` (metadata-action already pushes it).

### 14. Public readiness endpoint returns raw errors (`api/health/health.go:31-34`)

During an outage `/health/ready` publishes e.g. `dial tcp 172.18.0.x:5432: connect: connection refused`. Also, the Firebase checker verifies a malformed token that fails before any network call, so it always passes (`api/health/firebase_checker.go:32`).

**Fix:** log the error, return a fixed `"unavailable"`; drop or replace the Firebase check.

### 15. AGENTS.md drift

Signatures of `JSONError`/`respondError` (now take `ctx`), "16 operations" (20, `AuditHandler` missing from the snippet and Audit from `include-tags`), "every mutating path takes the lock" (not `UpdateScore`, `DeleteGame`, `UpdateTeam`, `UpdatePlayer`), audit "anyone else gets 404" (non-owner gets 403 while the game exists, pinned in `audit_test.go`), `make lint` "no separate go fmt" (Makefile runs `go fmt` and `go fix`), "keep golangci-lint in step with the hook rev" (pin is gone). Also `response.go:27` describes a header the function doesn't set.

## Nice to have

### 16. Unused preload (`pkg/game/repository.go:29`)

`Teams.Players.Scores` is never read; every game read loads all scores twice and it feeds #5. Delete the line.

### 17. Firebase `GetUsers` on every game response (`api/handlers/games_handler.go:46`)

No own deadline, and it rejects >100 identifiers, so the super-admin list silently loses owner emails. Wrap in `context.WithTimeout(…, 2s)` and chunk by 100.

### 18. No DB timeouts (`deploy/compose.yaml` DSN)

Add `options='-c lock_timeout=5s -c statement_timeout=10s'` as a safety net (also caps #4).

### 19. Setup seed is `time.Now().Unix()` (`pkg/game/service.go:307`)

Two `POST /setup` within one second produce the identical assignment, so a quick "reshuffle" does nothing.

### 20. Build and dev details

`Makefile:6` `-a` defeats the build cache mount; `Makefile:3` `uname -m` yields `x86_64` on Linux (not a GOARCH, use `go env GOARCH`); `docker-compose.yml:9` publishes dev Postgres on all interfaces (use `127.0.0.1:5432:5432`); `deploy/deploy.yml:90` `backup: true` keeps rotated secrets on the host.

Left out (smaller): 403-vs-404 game existence oracle on sequential IDs, `RemoveOwner` of a non-owner returning "Game not found", no token revocation check (1 h window after disabling a user), audit index comment says `DESC`.

## What is done well

- Authorization everywhere (owner OR super admin), no cross-game IDOR with privilege gain, all SQL parameterized.
- `lockGame`/`WithinSetup` with `CountRelated` instead of trusting preloaded slices, and `TestConcurrentTeamCreateAndSetup` proving the race.
- One lifecycle rule (`ensureTransitionAllowed`) with table-driven tests.
- `respondError` with `errors.Is` table, all 2xx via `writeJSON`.
- Audit via triggers: actor callback at the right hook, delete order preserving score history, exposed column set pinned by a test.
- Metric labels use the route pattern; body size limit, server timeouts, graceful shutdown, non-root container, `permissions: {}` in workflows, pinned SSH host key.

**Not checked:** integration tests were not run during the review; homelab repo (Caddy/HSTS) and Firebase console settings (self sign-up) are outside this repo.
