# SimHockey API

## Project Overview

SimHockey is a Golang-based HTTP API designed to simulate hockey leagues (College Hockey League \[CHL] and Professional Hockey League \[PHL]). It provides endpoints for league data management, free agency workflows, trade synchronization, statistics export, and real-time updates via WebSockets and Discord integrations. Connects to (SimSN Interface 2.0)[https://github.com/CalebRose/simsn-interface-v2].

## Repository Structure

```
.
├── main.go               # application entrypoint and router setup
├── .env                  # environment variables (loaded via godotenv)
├── .gitignore            # files to ignore in Git
├── controllers/          # HTTP handler functions organized by domain
├── dbprovider/           # database initialization and connection pooling (SSH support)
├── middleware/           # HTTP middleware (CORS, logging, etc.)
├── engine/               # core simulation logic (game events, penalties, scoring, etc.)
├── managers/             # business logic orchestrating league operations (schedules, drafting, trading, progression)
├── repository/           # data access layer for reading/writing domain models
├── structs/              # domain model definitions (teams, players, trades, timestamps)
├── ws/                   # WebSocket server and broadcast logic for timestamp updates
├── ts/                   # TypeScript model definitions for testing/frontend
├── data/                 # seed data and JSON assets (face data, name lists)
├── _util/                # helper utilities (CSV import/export, common helpers)
├── test_results/         # example outputs and test artifacts
└── readme.md             # this file
```

### Highlights of Key Directories

- **controllers/**: Contains files like `AdminController.go`, `BootstrapController.go`, `ExportController.go`, `FreeAgencyController.go`, `TradeController.go`, `WebsocketController.go`, etc., each grouping related HTTP handlers.
- **engine/**: Implements the core game engine (`events.go`, `penalties.go`, `basegame.go`, etc.), defining how matches, scoring, and penalties are simulated.
- **managers/**: High-level orchestration for operations such as drafting (`DraftManagers.go`), free agency (`FreeAgencyManager.go`), trading (`TradeManager.go`), progression of players (`ProgressionManager.go`), and more.
- **dbprovider/**: Sets up the database connection, supporting SSH tunnels and environment-based configuration.
- **repository/**: CRUD operations against the database models defined in `structs/`.
- **ws/**: WebSocket entrypoint (`WebsocketController.go`) and broadcasting logic (`broadcast.go`) for pushing timestamp updates to clients.

Test-run box scores append each skater's and goalie's archetype to their statistics rows. Older test results do not include archetypes.

## API Endpoints

### Health Check

- **GET** `/health`
  Returns basic service health metadata (version, release ID).

### Admin

- **GET** `/api/admin/generate/ts/models/` — Generate TypeScript model definitions from Go structs
- **GET** `/api/admin/run/fa/sync/` — Trigger a test free agency synchronization

### Bootstrap

- **GET** `/api/bootstrap/{collegeID}/{proID}` — Seed initial hockey data for a college and pro team

### Export

- **GET** `/api/export/pro/players/all` — Export all professional player data
- **GET** `/api/export/college/players/all` — Export all college player data
- **GET** `/api/export/stats/chl/{seasonID}/{weekID}/{gameType}` — Export CHL stats page content for a given season/week
- **GET** `/api/export/stats/phl/{seasonID}/{weekID}/{gameType}` — Export PHL stats page content for a given season/week

### Free Agency

- **POST** `/api/phl/freeagency/create/offer` — Create a free agency offer for a PHL player

### Trades

- **GET** `/api/trades/admin/accept/sync/{proposalID}` — Sync an accepted trade proposal
- **GET** `/api/trades/admin/veto/sync/{proposalID}` — Veto an accepted trade proposal
- **GET** `/api/trades/admin/cleanup` — Clean up rejected trade records

### Discord (DS)

- **GET** `/api/ds/chl/team/{teamID}/` — Fetch CHL team info for Discord bots
- **GET** `/api/ds/phl/team/{teamID}/` — Fetch PHL team info for Discord bots
- **GET** `/api/ds/chl/player/id/{id}` — Fetch CHL player by ID for Discord bots
- **GET** `/api/ds/chl/player/name/{firstName}/{lastName}/{abbr}` — Fetch CHL player by name for Discord bots
- **GET** `/api/ds/phl/player/id/{id}` — Fetch PHL player by ID for Discord bots
- **GET** `/api/ds/phl/player/name/{firstName}/{lastName}/{abbr}` — Fetch PHL player by name for Discord bots
- **GET** `/api/ds/chl/flex/{teamOneID}/{teamTwoID}/` — Compare CHL teams (flex comparison) via Discord
- **GET** `/api/ds/phl/flex/{teamOneID}/{teamTwoID}/` — Compare PHL teams (flex comparison) via Discord
- **GET** `/api/ds/chl/assign/discord/{teamID}/{discordID}` — Assign a Discord ID to a CHL team
- **GET** `/api/ds/phl/assign/discord/{teamID}/{discordID}` — Assign a Discord ID to a PHL team
- **GET** `/api/ds/chl/croots/class/{teamID}/` — Fetch CHL recruiting class by team ID for Discord
- **GET** `/api/ds/chl/croot/{id}` — Fetch an individual CHL recruit for Discord

### WebSocket

- **GET** `/ws` — Upgrade HTTP connection to WebSocket for real-time timestamp broadcasts

### Cronjobs

> _Details on cron jobs will be added at a later date._

### Admin reports

The recruiting sync writes pending reports to the Firestore `adminReports` collection for user-controlled CHL teams that spent no recruiting points, including teams with full recruiting classes. Reports include the team, recruiter (when available), week, and phase. A deterministic document ID prevents duplicate reports for the same team, week, and phase without overwriting an admin's updates.

The `responseType` values are `0` (resignation), `1` (missed recruiting), `2` (broken gameplan), `3` (trade transaction), and `4` (other). Recruiting reports use `reportType: "missed_recruiting"` and `reportedBy: "system"`. Report write failures are logged; they are not retried after the sync resets recruiting points.

CHL and PHL lineup runs also check all teams for incomplete rosters, including teams with manually managed or missing gameplans. Missing positions are reported with `reportType: "incomplete_roster"` and response type `2`, once per team, week, and phase. A later lineup run can retry a failed write; no report is generated until a lineup run checks the roster.

Processed PHL trades produce an admin report with `reportType: "trade_transaction"` and response type `3`, identifying both teams and the transferred players and picks. Saved proposals use a stable report ID; draft trades without a proposal ID use a new ID per processing. Write failures are logged and are not automatically retried. Draft trades are submitted as JSON via `POST /api/trades/draft/accept/trade/process`.

## Getting Started

> _Instructions for cloning, building, and running the API will be added soon._

Run `go test ./engine -run '^TestMomentum' -count=1 -v` to inspect momentum gains and estimated shot-selection probabilities for fixed pass sequences. These diagnostics are per decision, not per game.

Test games also export a `*_shot_telemetry.csv` file per game. Each row captures the pre-shot momentum and pass counts, player IDs, shot outcome, and applied shot bonus (blank if the scoring check was not reached). `play_number` is the 1-based row index in the play-by-play data, excluding its header, and is blank when no matching play was recorded. Shootout attempts are marked separately; a blank credited assister means no assist was credited for a goal. Pass counts reset after every shot attempt, including misses and blocks, and at faceoffs and turnovers. Momentum also resets, except that a successful counter adds momentum after the turnover. Breakaways can also add momentum.

Completed passes in Cycle Game, Umbrella, and East-West Motion add extra momentum of `0.03 * offensive intensity / 5` in every zone. This stacks with the existing long/back-pass bonus; other systems are unchanged.

Regular close and long shots use an accuracy threshold of 8. Their base scoring thresholds are 16 in college games and 16.5 in pro games, before overtime and streak adjustments. Shootout accuracy and scoring use their existing separate thresholds. These are calibration starting points; game-level miss, shots-on-goal, and save rates should be measured in new batches.

`zero_pass_streak_before` and `zero_pass_streak_after` record the shooting team's consecutive zero-pass attempts before and after each shot. Each team's streak resets on its next completed pass and persists through turnovers, goals, faceoffs, and periods. For a zero-pass shot, each previous shot in that streak increases the block chance by 4 percentage points, capped at 16 percentage points and a total block chance of 100%. If the shot is not blocked and is accurate, its scoring threshold also increases by 0.5 after two to four prior zero-pass shots, 1.0 after five to seven, or 1.5 after eight or more; this makes saves more likely without changing accuracy or shot selection. Shootout attempts do not affect streaks and leave these columns blank.

After a blocked shot, the defender has a counter-attack chance of 20% plus 2 percentage points per combined agility and passing modifier, adjusted by the defending system's turnover modifier minus the attacking system's modifier and clamped to 0–60%. A successful counter advances the defender one zone and adds 0.75 momentum after the turnover. Starting with a team's fifth consecutive zero-pass shot, a successful counter from the defending goal zone instead advances two zones to neutral; counters from the defending zone still advance one zone to neutral. A completed pass resets that team's streak and removes this extra advancement. Shot telemetry records the chance, result, and destination. The same system turnover adjustment changes stick-check event weight, with a minimum weight of 1.

When a zero-pass shot misses and the defending team recovers it, including through a puck battle, the recovering player has half the blocked-shot counter chance, using the shooting team's pre-recovery system context. A successful counter advances one zone from the shot's current zone and adds 0.75 momentum; the blocked-shot streak's two-zone advancement does not apply. Misses following a pass, attacking recoveries, unresolved recoveries, and shootout attempts do not trigger this check. Counter telemetry identifies these checks with the `missed` outcome.

Goalie lineups have a `GoalieCounterPreference` integer from 0 to 100. After a save, this is the percentage chance the active goalie tries a counter instead of covering; 0 always covers and 100 always tries. A counter succeeds with `clamp(20 + 2 * (goalie vision modifier + passing modifier), 0, 60)` percent. It sends a completed long pass to a teammate one zone ahead and adds 0.75 momentum in addition to the usual pass bonuses. If the check fails, the goalie attempts a normal pass, which may be intercepted. The default is 0, so existing and newly created lineups always cover until configured. Lineup update requests must include this field to preserve a nonzero preference; omitted values become 0. Starter and backup preferences are independent. Shot telemetry records the choice and counter outcome in the `goalie_*` columns when the goalie makes the decision.

Before deploying this setting, migrate the college and professional lineup tables. For the default MySQL/GORM table names, run the following once through the normal database migration process. Existing rows default to 0; no migration runs automatically.

```sql
ALTER TABLE college_lineups ADD COLUMN goalie_counter_preference TINYINT UNSIGNED NOT NULL DEFAULT 0;
ALTER TABLE professional_lineups ADD COLUMN goalie_counter_preference TINYINT UNSIGNED NOT NULL DEFAULT 0;
```

If the earlier nullable version of these columns was already added, instead update NULL values to 0 and change each column to `TINYINT UNSIGNED NOT NULL DEFAULT 0`, preserving existing non-NULL preferences.

In the offensive and attacking goal zones, system-adjusted regular-pass weight is at least 8 and base shot weight is capped at four times that pass weight. After this guard, each consecutive completed pass adds 10 to shot weight, up to four passes (a maximum bonus of 40); saved lineup allocations are unchanged.
