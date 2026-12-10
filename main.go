package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata" // embed tz database; the alpine runtime image has none

	"github.com/CalebRose/SimHockey/controllers"
	"github.com/CalebRose/SimHockey/dbprovider"
	"github.com/CalebRose/SimHockey/middleware"
	"github.com/CalebRose/SimHockey/structs"
	"github.com/CalebRose/SimHockey/ws"
	"github.com/gorilla/handlers"
	"github.com/gorilla/mux"
	"github.com/joho/godotenv"
	"github.com/nelkinda/health-go"
	"github.com/nelkinda/health-go/checks/sendgrid"
	"github.com/robfig/cron/v3"
)

func InitialMigration() {
	initiate := dbprovider.GetInstance().InitDatabase()
	if !initiate {
		log.Println("Initiate pool failure... Ending application")
		os.Exit(1)
	}
}

func monitorDBForUpdates() {
	var ts structs.Timestamp
	for {
		currentTS := controllers.GetUpdatedTimestamp()
		if currentTS.UpdatedAt.After(ts.UpdatedAt) {
			ts = currentTS
			err := ws.BroadcastTSUpdate(ts)
			if err != nil {
				log.Printf("Error broadcasting timestamp: %v", err)
			}
		}

		time.Sleep(60 * time.Second)
	}
}

func handleRequests() http.Handler {
	myRouter := mux.NewRouter().StrictSlash(true)

	// Handler & Middleware
	loadEnvs()
	origins := os.Getenv("ORIGIN_ALLOWED")
	originsOk := handlers.AllowedOrigins([]string{origins})
	headersOk := handlers.AllowedHeaders([]string{"Content-Type", "Authorization", "Accept", "X-Requested-With", "Access-Control-Request-Method", "Access-Control-Request-Headers", "Access-Control-Allow-Origin"})
	methodsOk := handlers.AllowedMethods([]string{"GET", "POST", "OPTIONS", "PUT", "HEAD"})
	apiRouter := myRouter.PathPrefix("/api").Subrouter()
	apiRouter.Use(middleware.GzipMiddleware)

	// Health Controls
	HealthCheck := health.New(
		health.Health{
			Version:   "1",
			ReleaseID: "0.0.7-SNAPSHOT",
		},
		sendgrid.Health(),
	)
	myRouter.HandleFunc("/health", HealthCheck.Handler).Methods("GET")

	// Admin
	apiRouter.HandleFunc("/admin/generate/ts/models/", controllers.CreateTSModelsFile).Methods("GET")
	// apiRouter.HandleFunc("/admin/test/engine/", controllers.TestEngine).Methods("GET")
	apiRouter.HandleFunc("/admin/timestamp/", controllers.GetCurrentTimestamp).Methods("GET")
	// apiRouter.HandleFunc("/admin/ai/generate/college/lineups/", controllers.RunAICollegeLineups).Methods("GET")
	// apiRouter.HandleFunc("/admin/ai/generate/gameplans/", controllers.CreateGameplans).Methods("GET")
	// apiRouter.HandleFunc("/admin/ai/generate/optimal/systems/", controllers.RunAISelectOptimalSystems).Methods("GET")
	// apiRouter.HandleFunc("/admin/ai/generate/pro/lineups/", controllers.RunAIProLineups).Methods("GET")
	// apiRouter.HandleFunc("/admin/show/results/", controllers.ShowGameResults).Methods("GET")
	// apiRouter.HandleFunc("/admin/sync/week/", controllers.SyncToNextWeek).Methods("GET")
	// 	// apiRouter.HandleFunc("/admin/assign/ranks/", controllers.AssignAllRecruitRanks).Methods("GET")
	// apiRouter.HandleFunc("/admin/generate/test/college/teams/", controllers.GenerateCollegeTeams).Methods("GET")
	// apiRouter.HandleFunc("/admin/import/phl/teams/", controllers.GenerateProTeams).Methods("GET")
	// apiRouter.HandleFunc("/admin/generate/init/college/rosters/", controllers.GenerateInitialRosters).Methods("GET")
	// apiRouter.HandleFunc("/admin/generate/chl/rosters/", controllers.GenerateCHLRosters).Methods("GET")
	// apiRouter.HandleFunc("/admin/generate/college/recruits/", controllers.GenerateCroots).Methods("GET")
	// apiRouter.HandleFunc("/admin/generate/custom/recruits/", controllers.GenerateCustomCroots).Methods("GET")
	// apiRouter.HandleFunc("/admin/generate/phl/schedule/", controllers.GeneratePHLSchedule).Methods("GET")
	// apiRouter.HandleFunc("/admin/generate/chl/schedule/", controllers.GenerateCHLSchedule).Methods("GET")
	// apiRouter.HandleFunc("/admin/generate/chl/tourney/schedule/", controllers.GenerateCHLTourneySchedule).Methods("GET")
	// apiRouter.HandleFunc("/admin/generate/phl/playoff/games/", controllers.GenerateProPlayoffGames).Methods("GET")
	// apiRouter.HandleFunc("/admin/generate/pairwise/ranks/", controllers.GeneratePairwiseRanks).Methods("GET")
	// apiRouter.HandleFunc("/admin/generate/phl/draft/warrooms/", controllers.GeneratePHLDraftWarRooms).Methods("GET")
	// apiRouter.HandleFunc("/admin/season/migration/", controllers.SeasonMigration).Methods("GET")

	// apiRouter.HandleFunc("/admin/generate/pre/schedule/", controllers.GeneratePreseasonGames).Methods("GET")
	// apiRouter.HandleFunc("/admin/generate/canada/schedule/", controllers.GenerateCanadaGames).Methods("GET")
	// apiRouter.HandleFunc("/admin/generate/test/pro/rosters/", controllers.GenerateProTestData).Methods("GET")
	// apiRouter.HandleFunc("/admin/generate/capsheets/", controllers.GenerateCapsheets).Methods("GET")
	// apiRouter.HandleFunc("/admin/generate/fa/preferences/", controllers.AddFAPreferences).Methods("GET")
	// apiRouter.HandleFunc("/admin/generate/recruiting/systems/", controllers.GenerateSystemsForRecruitingProfile).Methods("GET")

	// Import / Fix
	// apiRouter.HandleFunc("/admin/import/phl/order/", controllers.ImportPHLDraftOrder).Methods("GET")
	// apiRouter.HandleFunc("/admin/import/hockey/invitationals/", controllers.ImportHockeyInvitationals).Methods("GET")
	// apiRouter.HandleFunc("/simhck/fix/standings/tables/", controllers.FixStandingsTables).Methods("GET")
	// apiRouter.HandleFunc("/simhck/fix/missing/rookie/contracts/", controllers.FixAddingRookieContracts).Methods("GET")
	// apiRouter.HandleFunc("/simhck/fix/postseason/tournament/", controllers.PrepareCHLPostSeasonGamesFormat).Methods("GET")
	// apiRouter.HandleFunc("/simhck/fix/graduated/pro/players/", controllers.FixGraduatedProPlayers).Methods("GET")
	// apiRouter.HandleFunc("/simhck/add/retirement/age/", controllers.AddRetirementAge).Methods("GET")
	// apiRouter.HandleFunc("/simhck/extend/phl/players/", controllers.ExtendPHLPlayers).Methods("GET")
	// apiRouter.HandleFunc("/simhck/fix/sim/phl/retired/players/", controllers.FixSimPHLRetiredPlayers).Methods("GET")
	// apiRouter.HandleFunc("/simhck/add/expansion/picks/", controllers.AddExpansionDraftPickData).Methods("GET")
	// apiRouter.HandleFunc("/simhck/run/expansion/draft/", controllers.RunExpansionDraftCSV).Methods("GET")
	// apiRouter.HandleFunc("/simhck/add/compensation/picks/mid/round/", controllers.AddCompensationPicksMidRound).Methods("GET")

	// Run
	// apiRouter.HandleFunc("/admin/run/fa/sync/", controllers.TestFASync).Methods("GET")
	// apiRouter.HandleFunc("/admin/run/fa/sync/", controllers.TestFAOffers).Methods("GET")
	// apiRouter.HandleFunc("/admin/ai/fill/boards", controllers.FillAIBoards).Methods("GET")
	// apiRouter.HandleFunc("/admin/ai/sync/boards", controllers.SyncAIBoards).Methods("GET")
	// apiRouter.HandleFunc("/simhck/sync/recruiting/", controllers.SyncRecruiting).Methods("GET")
	// apiRouter.HandleFunc("/simhck/update/team/ranks/", controllers.UpdateTeamRankings).Methods("GET")

	// Postseason
	// apiRouter.HandleFunc("/admin/postseason/college/walkons/", controllers.GenerateWalkons).Methods("GET")
	// apiRouter.HandleFunc("/admin/postseason/college/progression/", controllers.ProgressCollegePlayers).Methods("GET")
	// apiRouter.HandleFunc("/admin/postseason/pro/progression/", controllers.ProgressProPlayers).Methods("GET")
	// apiRouter.HandleFunc("/admin/postseason/draftees/table/fix/", controllers.FixDraftablePlayersTable).Methods("GET")
	// apiRouter.HandleFunc("/admin/postseason/fix/", controllers.FixHistoricCollegePlayerData).Methods("GET")
	// apiRouter.HandleFunc("/admin/postseason/migration/", controllers.SeasonMigration).Methods("GET")
	// apiRouter.HandleFunc("/admin/preseason/poll/", controllers.GeneratePreseasonPoll).Methods("GET")
	// Bootstrap
	apiRouter.HandleFunc("/bootstrap/{collegeID}/{proID}", controllers.BootstrapHockeyData).Methods("GET")
	apiRouter.HandleFunc("/bootstrap/teams/", controllers.BootstrapTeamData).Methods("GET")
	apiRouter.HandleFunc("/bootstrap/news/{collegeID}/{proID}", controllers.BootstrapNewsData).Methods("GET")
	apiRouter.HandleFunc("/bootstrap/stats/{collegeID}/{proID}", controllers.BootstrapStatsData).Methods("GET")
	apiRouter.HandleFunc("/bootstrap/lineups/{collegeID}/{proID}", controllers.BootstrapLineUpsData).Methods("GET")
	apiRouter.HandleFunc("/bootstrap/schedule/{collegeID}/{proID}/{username}", controllers.BootstrapScheduleData).Methods("GET")

	// Draft
	apiRouter.HandleFunc("/phl/draft/export/picks", controllers.ExportDraftedPicks).Methods("POST")
	apiRouter.HandleFunc("/phl/draft/page/{teamID}", controllers.GetDraftPageData).Methods("GET")
	apiRouter.HandleFunc("/phl/draft/create/scoutprofile", controllers.AddPlayerToScoutBoard).Methods("POST")
	apiRouter.HandleFunc("/phl/draft/reveal/attribute", controllers.RevealScoutingAttribute).Methods("POST")
	apiRouter.HandleFunc("/phl/draft/remove/{id}", controllers.RemovePlayerFromScoutBoard).Methods("GET")
	apiRouter.HandleFunc("/phl/draft/scout/{id}", controllers.GetScoutingDataByDraftee).Methods("GET")

	// Exports
	apiRouter.HandleFunc("/export/pro/players/all", controllers.ExportAllProPlayers).Methods("GET")
	apiRouter.HandleFunc("/export/college/players/all", controllers.ExportAllCollegePlayers).Methods("GET")
	apiRouter.HandleFunc("/export/college/recruits/all", controllers.ExportCHLRecruits).Methods("GET")
	apiRouter.HandleFunc("/export/college/roster/{teamID}", controllers.ExportCollegeRoster).Methods("GET")
	apiRouter.HandleFunc("/export/draftable/players", controllers.ExportDraftablePlayersToCSV).Methods("GET")
	apiRouter.HandleFunc("/export/pro/roster/{teamID}", controllers.ExportProRoster).Methods("GET")
	apiRouter.HandleFunc("/export/pro/freeagents", controllers.ExportProFreeAgents).Methods("GET")
	// apiRouter.HandleFunc("/backfill/achievements", controllers.BackfillAchievements).Methods("GET")
	apiRouter.HandleFunc("/export/stats/chl/{seasonID}/{weekID}/{viewType}/{gameType}", controllers.ExportCHLStatsPageContentForSeason).Methods("GET")
	apiRouter.HandleFunc("/export/stats/phl/{seasonID}/{weekID}/{viewType}/{gameType}", controllers.ExportProStatsPageContent).Methods("GET")
	apiRouter.HandleFunc("/export/stats/phl/expansion/{seasonID}/{weekID}/{viewType}/{gameType}", controllers.ExportExpansionPlayerSheet).Methods("GET")
	apiRouter.HandleFunc("/games/export/results/{seasonID}/{weekID}/{timeslot}", controllers.ExportHCKGameResults).Methods("GET")
	apiRouter.HandleFunc("/games/result/export/chl/{gameID}", controllers.ExportCollegePlayByPlayResults).Methods("GET")
	apiRouter.HandleFunc("/games/result/export/phl/{gameID}", controllers.ExportProPlayByPlayResults).Methods("GET")

	// Fixes
	apiRouter.HandleFunc("/fixes/profile/modifiers", controllers.FixRecruitProfileModifiers)

	// Free Agency
	apiRouter.HandleFunc("/phl/freeagency/toggle", controllers.ToggleFreeAgency).Methods("GET")
	apiRouter.HandleFunc("/phl/freeagency/create/offer", controllers.CreateFreeAgencyOffer).Methods("POST")
	apiRouter.HandleFunc("/phl/freeagency/cancel/offer", controllers.CancelFreeAgencyOffer).Methods("POST")
	apiRouter.HandleFunc("/phl/waiverwire/create/offer", controllers.CreateWaiverWireOffer).Methods("POST")
	apiRouter.HandleFunc("/phl/waiverwire/cancel/offer", controllers.CancelWaiverWireOffer).Methods("POST")
	// apiRouter.HandleFunc("/phl/extensions/sync", controllers.TestExtensionSyncs).Methods("GET")

	// Games
	apiRouter.HandleFunc("/games/result/chl/{gameID}", controllers.GetCollegeGameResultsByGameID).Methods("GET")
	apiRouter.HandleFunc("/games/result/phl/{gameID}", controllers.GetProGameResultsByGameID).Methods("GET")

	// Imports
	// apiRouter.HandleFunc("/admin/import/pro/rosters/", controllers.ImportProRosters).Methods("GET")
	// apiRouter.HandleFunc("/admin/import/chl/team/profiles/", controllers.ImportTeamProfileRecords).Methods("GET")
	apiRouter.HandleFunc("/admin/import/ooc/schedule/", controllers.GenerateRemainingOOCSchedule).Methods("GET")

	// Migrations
	// apiRouter.HandleFunc("/migrate/faces", controllers.MigrateFaceData).Methods("GET")
	// apiRouter.HandleFunc("/migrate/stats/fix", controllers.FixSeasonStatTables).Methods("GET")
	// apiRouter.HandleFunc("/migrate/croots/fix", controllers.FixAddingCroots).Methods("GET")

	// Notifications
	apiRouter.HandleFunc("/notification/toggle/{notiID}", controllers.ToggleNotificationAsRead).Methods("GET")
	apiRouter.HandleFunc("/notification/delete/{notiID}", controllers.DeleteNotification).Methods("GET")

	// Poll Controls
	apiRouter.HandleFunc("/college/poll/create/", controllers.CreatePollSubmission).Methods("POST")
	apiRouter.HandleFunc("/college/poll/sync", controllers.SyncCollegePoll).Methods("GET")

	// Requests
	// apiRouter.HandleFunc("/admin/import/pro/teams/", controllers.GenerateProTeams).Methods("GET")
	apiRouter.HandleFunc("/admin/requests/hck/", controllers.GetAllHCKRequests).Methods("GET")
	apiRouter.HandleFunc("/requests/view/chl/{teamID}", controllers.ViewCHLTeamUponRequest).Methods("GET")
	apiRouter.HandleFunc("/requests/view/phl/{teamID}", controllers.ViewPHLTeamUponRequest).Methods("GET")
	apiRouter.HandleFunc("/chl/requests/approve", controllers.ApproveCHLTeamRequest).Methods("POST")
	apiRouter.HandleFunc("/phl/requests/approve", controllers.ApprovePHLTeamRequest).Methods("POST")
	apiRouter.HandleFunc("/chl/requests/create", controllers.CreateCHLTeamRequest).Methods("POST")
	apiRouter.HandleFunc("/phl/requests/create", controllers.CreatePHLTeamRequest).Methods("POST")
	apiRouter.HandleFunc("/chl/requests/reject", controllers.RejectCHLTeamRequest).Methods("POST")
	apiRouter.HandleFunc("/phl/requests/reject", controllers.RejectPHLTeamRequest).Methods("POST")

	// Recruiting
	apiRouter.HandleFunc("/recruiting/add/recruit/", controllers.CreateRecruitPlayerProfile).Methods("POST")
	apiRouter.HandleFunc("/recruiting/custom/croot/", controllers.CreateCustomCroot).Methods("POST")
	apiRouter.HandleFunc("/recruiting/remove/recruit/", controllers.RemoveRecruitFromBoard).Methods("POST")
	apiRouter.HandleFunc("/recruiting/toggle/scholarship/", controllers.SendScholarshipToRecruit).Methods("POST")
	apiRouter.HandleFunc("/recruiting/scout/attribute/", controllers.ScoutAttribute).Methods("POST")
	apiRouter.HandleFunc("/recruiting/save/board/", controllers.SaveRecruitingBoard).Methods("POST")
	apiRouter.HandleFunc("/recruiting/save/ai/", controllers.ToggleAIBehavior).Methods("POST")

	// Roster Page
	apiRouter.HandleFunc("/chl/roster/cut/{playerID}", controllers.CutCHLPlayerFromRoster).Methods("GET")
	apiRouter.HandleFunc("/chl/roster/redshirt/{playerID}", controllers.RedshirtCHLPlayer).Methods("GET")
	apiRouter.HandleFunc("/chl/roster/promise/{playerID}", controllers.PromiseCHLPlayer).Methods("POST")
	apiRouter.HandleFunc("/chl/roster/injury/reserve/{playerID}", controllers.PlaceCHLPlayerOnInjuryReserve).Methods("GET")
	apiRouter.HandleFunc("/phl/roster/cut/{playerID}", controllers.CutPHLPlayerFromRoster).Methods("GET")
	apiRouter.HandleFunc("/phl/roster/affiliate/{playerID}", controllers.SendPHLPlayerToAffiliate).Methods("GET")
	apiRouter.HandleFunc("/phl/roster/tradeblock/{playerID}", controllers.SendPHLPlayerToTradeBlock).Methods("GET")
	apiRouter.HandleFunc("/phl/roster/injury/reserve/{playerID}", controllers.PlacePHLPlayerOnInjuryReserve).Methods("GET")
	apiRouter.HandleFunc("/phl/roster/extend/create/{playerID}", controllers.ExtendPHLPlayer).Methods("POST")
	apiRouter.HandleFunc("/phl/roster/extend/cancel/{playerID}", controllers.CancelPHLPlayerExtension).Methods("POST")
	apiRouter.HandleFunc("/phl/roster/bringup/college/player/{draftPickID}", controllers.BringUpCollegePlayerToPros).Methods("GET")

	// Strategy
	apiRouter.HandleFunc("/chl/strategy/update", controllers.SaveCHLLineups).Methods("POST")
	apiRouter.HandleFunc("/chl/gameplan/update", controllers.SaveCHLGameplan).Methods("POST")
	apiRouter.HandleFunc("/phl/strategy/update", controllers.SavePHLLineups).Methods("POST")
	apiRouter.HandleFunc("/phl/gameplan/update", controllers.SavePHLGameplan).Methods("POST")

	// Stats
	apiRouter.HandleFunc("/statistics/interface/chl/{seasonID}/{weekID}/{viewType}/{gameType}", controllers.GetCHLStatsPageContentForSeason).Methods("GET")
	apiRouter.HandleFunc("/statistics/interface/phl/{seasonID}/{weekID}/{viewType}/{gameType}", controllers.GetProStatsPageContent).Methods("GET")

	// Teams
	apiRouter.HandleFunc("/chl/teams/remove/{teamID}", controllers.RemoveUserFromCollegeTeam).Methods("GET")
	// apiRouter.HandleFunc("/chl/teams/generate/grades", controllers.GenerateCHLTeamLetterGrades).Methods("GET")
	apiRouter.HandleFunc("/phl/teams/remove/user", controllers.RemoveUserFromProTeam).Methods("POST")

	// Trades
	apiRouter.HandleFunc("/trades/phl/preferences/update", controllers.UpdateTradePreferences).Methods("POST")
	apiRouter.HandleFunc("/trades/phl/create/proposal", controllers.CreateTradeProposal).Methods("POST")
	apiRouter.HandleFunc("/trades/phl/proposal/accept/{proposalID}", controllers.AcceptTradeOffer).Methods("GET")
	apiRouter.HandleFunc("/trades/phl/proposal/reject/{proposalID}", controllers.RejectTradeOffer).Methods("GET")
	apiRouter.HandleFunc("/trades/phl/proposal/cancel/{proposalID}", controllers.CancelTradeOffer).Methods("GET")
	apiRouter.HandleFunc("/trades/admin/accept/sync/{proposalID}", controllers.SyncAcceptedTrade).Methods("GET")
	apiRouter.HandleFunc("/trades/draft/accept/trade/process", controllers.SyncAcceptedDraftTrade).Methods("POST")
	apiRouter.HandleFunc("/trades/admin/veto/sync/{proposalID}", controllers.VetoAcceptedTrade).Methods("GET")
	apiRouter.HandleFunc("/trades/admin/cleanup", controllers.CleanUpRejectedTrades).Methods("GET")

	// Transfer Portal
	// apiRouter.HandleFunc("/portal/transfer/intention", controllers.ProcessTransferIntention).Methods("GET")
	// apiRouter.HandleFunc("/portal/transfer/pre/promises", controllers.ProcessPrePortalPromises).Methods("GET")
	apiRouter.HandleFunc("/portal/transfer/enter/portal", controllers.EnterTheTransferPortal).Methods("GET")
	apiRouter.HandleFunc("/portal/transfer/sync", controllers.SyncTransferPortal).Methods("GET")
	apiRouter.HandleFunc("/portal/ai/generate/profiles", controllers.FillUpTransferBoardsAI).Methods("GET")
	apiRouter.HandleFunc("/portal/ai/allocate/profiles", controllers.AllocateAndPromisePlayersAI).Methods("GET")
	// apiRouter.HandleFunc("/portal/page/data/{teamID}", controllers.GetTransferPortalPageData).Methods("GET")
	apiRouter.HandleFunc("/portal/scout/attribute/", controllers.ScoutPortalAttribute).Methods("POST")
	apiRouter.HandleFunc("/portal/profile/create", controllers.AddTransferPlayerToBoard).Methods("POST")
	apiRouter.HandleFunc("/portal/profile/remove", controllers.RemovePlayerFromTransferPortalBoard).Methods("POST")
	apiRouter.HandleFunc("/portal/saveboard", controllers.SaveTransferBoard).Methods("POST")
	apiRouter.HandleFunc("/portal/promise/create", controllers.CreatePromise).Methods("POST")
	apiRouter.HandleFunc("/portal/promise/sync", controllers.SyncPromises).Methods("GET")
	apiRouter.HandleFunc("/portal/promise/cancel/{promiseID}", controllers.CancelPromise).Methods("GET")
	apiRouter.HandleFunc("/portal/promise/player/{playerID}/{teamID}", controllers.GetPromiseByPlayerID).Methods("GET")
	// apiRouter.HandleFunc("/portal/player/scout/{id}", controllers.GetScoutingDataByTransfer).Methods("GET")
	apiRouter.HandleFunc("/portal/export/players/", controllers.ExportPortalPlayersToCSV).Methods("GET")
	apiRouter.HandleFunc("/portal/refill/teams/", controllers.RefillCollegeTeamsWithPortalPlayers).Methods("GET")

	// Discord
	apiRouter.HandleFunc("/ds/chl/team/{teamID}/", controllers.GetCHLTeamByTeamIDForDiscord).Methods("GET")
	apiRouter.HandleFunc("/ds/phl/team/{teamID}/", controllers.GetPHLTeamByTeamIDForDiscord).Methods("GET")
	apiRouter.HandleFunc("/ds/chl/player/id/{id}", controllers.GetCHLPlayerForDiscord).Methods("GET")
	apiRouter.HandleFunc("/ds/chl/player/name/{firstName}/{lastName}/{abbr}", controllers.GetCHLPlayerByName).Methods("GET")
	apiRouter.HandleFunc("/ds/phl/player/id/{id}", controllers.GetPHLPlayerForDiscord).Methods("GET")
	apiRouter.HandleFunc("/ds/phl/player/name/{firstName}/{lastName}/{abbr}", controllers.GetPHLPlayerByName).Methods("GET")
	apiRouter.HandleFunc("/ds/chl/flex/{teamOneID}/{teamTwoID}/", controllers.CompareCHLTeams).Methods("GET")
	apiRouter.HandleFunc("/ds/phl/flex/{teamOneID}/{teamTwoID}/", controllers.ComparePHLTeams).Methods("GET")
	apiRouter.HandleFunc("/ds/chl/assign/discord/{teamID}/{discordID}", controllers.AssignDiscordIDToCHLTeam).Methods("GET")
	apiRouter.HandleFunc("/ds/phl/assign/discord/{teamID}/{discordID}", controllers.AssignDiscordIDToPHLTeam).Methods("GET")
	apiRouter.HandleFunc("/ds/chl/croots/class/{teamID}/", controllers.GetCHLRecruitingClassByTeamID).Methods("GET")
	apiRouter.HandleFunc("/ds/chl/croot/{id}", controllers.GetCHLRecruitViaDiscord).Methods("GET")
	apiRouter.HandleFunc("/ds/chl/stream/{streamType}/", controllers.GetCHLGameStreams).Methods("GET")
	apiRouter.HandleFunc("/ds/phl/stream/{streamType}/", controllers.GetPHLGameStreams).Methods("GET")
	apiRouter.HandleFunc("/ds/chl/reveal/results/{gameID}/", controllers.RevealCHLGameResults).Methods("GET")
	apiRouter.HandleFunc("/ds/phl/reveal/results/{gameID}/", controllers.RevealPHLGameResults).Methods("GET")

	// Scheduler Controls (CHL)
	apiRouter.HandleFunc("/chl/scheduler/game/request/create", controllers.CreateCHLGameRequest).Methods("POST")
	apiRouter.HandleFunc("/chl/scheduler/game/request/accept/{requestID}", controllers.AcceptCHLGameRequest).Methods("GET")
	apiRouter.HandleFunc("/chl/scheduler/game/request/reject/{requestID}", controllers.RejectCHLGameRequest).Methods("GET")
	apiRouter.HandleFunc("/chl/scheduler/game/request/process/{requestID}", controllers.ProcessCHLGameRequest).Methods("GET")
	apiRouter.HandleFunc("/chl/scheduler/game/request/veto/{requestID}", controllers.VetoCHLGameRequest).Methods("GET")
	apiRouter.HandleFunc("/chl/scheduler/invitational/request/create", controllers.CreateCHLInvitationalRequest).Methods("POST")
	apiRouter.HandleFunc("/chl/scheduler/invitational/request/process/{requestID}", controllers.ProcessHockeyInvitationalRequest).Methods("GET")
	apiRouter.HandleFunc("/chl/scheduler/invitational/request/veto/{requestID}", controllers.VetoHockeyInvitationalRequest).Methods("GET")
	apiRouter.HandleFunc("/chl/scheduler/invitational/request/cancel/{requestID}", controllers.CancelCHLInvitationalRequest).Methods("GET")
	// apiRouter.HandleFunc("/chl/scheduler/invitational/generate/permanent", controllers.GeneratePermanentInvitationals).Methods("GET")

	// Games
	apiRouter.HandleFunc("/games/result/chl/{gameID}", controllers.GetCollegeGameResultsByGameID).Methods("GET")
	apiRouter.HandleFunc("/games/result/phl/{gameID}", controllers.GetProGameResultsByGameID).Methods("GET")

	// --- NEW LIVE SCOREBOARD ROUTES ADDED HERE ---
	apiRouter.HandleFunc("/games/live/chl", controllers.GetLiveGamesHub).Methods("GET")
	apiRouter.HandleFunc("/games/live/phl", controllers.GetLiveGamesHub).Methods("GET")
	apiRouter.HandleFunc("/games/plays/bulk/chl", controllers.GetBulkPlayByPlay).Methods("GET")
	apiRouter.HandleFunc("/games/plays/bulk/phl", controllers.GetBulkPlayByPlay).Methods("GET")
	apiRouter.HandleFunc("/games/live-plays/{league}/{gameID}", controllers.GetLivePlays).Methods("GET")
	apiRouter.HandleFunc("/games/hck/games/stream/queue/{league}", controllers.GetHCKGameQueue).Methods("GET")
	apiRouter.HandleFunc("/games/chl/live-plays/test/", controllers.TestCHLCronJob).Methods("GET")

	// apiRouter.HandleFunc("/games/phl/live-plays/test/", controllers.TestPHLCronJob).Methods("GET")

	// ---------------------------------------------

	// Websocket
	myRouter.HandleFunc("/ws", ws.WebSocketHandler)

	return handlers.CORS(originsOk, headersOk, methodsOk)(myRouter)
}

func loadEnvs() {
	err := godotenv.Load(".env")
	if err != nil {
		fmt.Println("CANNOT LOAD ENV VARIABLES")
	}
}

func handleCron() *cron.Cron {
	location, err := time.LoadLocation("America/New_York")
	if err != nil {
		log.Fatalf("Unable to load cron timezone America/New_York: %v", err)
	}
	c := cron.New(cron.WithLocation(location))
	runJobs := os.Getenv("RUN_JOBS")
	if runJobs != "false" {
		// College Crons
		c.AddFunc("0 12 * * 3", controllers.SyncRecruitingViaCron)
		c.AddFunc("0 0 * * 4,6", controllers.SyncAIBoardsViaCron)
		c.AddFunc("0 2 * * 4", controllers.FillAIBoardsViaCron)

		// Pro Crons
		c.AddFunc("30 12 * * *", controllers.SyncFreeAgencyViaCron)

		// Game & Streaming Crons
		c.AddFunc("0 7 * * 0,2,4,6", controllers.RunAIGameplanViaCron)
		c.AddFunc("0 10 * * 0,2,4,6", controllers.RunTheGamesViaCron)
		c.AddFunc("30 10 * * 0,2,4,6", controllers.StreamCHLGamesToInterfaceViaCron)
		c.AddFunc("35 10 * * 0,2,4,6", controllers.StreamPHLGamesToInterfaceViaCron)
		c.AddFunc("0 15 * * 0,2,4,6", controllers.ShowResultsViaCron)

		c.AddFunc("0 19 * * 0", controllers.SyncToNextWeekViaCron)
		c.AddFunc("0 0 * * 1", controllers.RunPostSeasonMigrationViaCron)
	}

	c.Start()

	return c
}

func main() {
	loadEnvs()
	InitialMigration()
	fmt.Println("Setting up polling...")
	go monitorDBForUpdates()

	fmt.Println("Loading cron...")
	cronJobs := handleCron()
	fmt.Println("Loading Handler Requests.")
	fmt.Println("Hockey Server Initialized.")
	srv := &http.Server{
		Addr:    ":8080",
		Handler: handleRequests(),
	}

	go func() {
		fmt.Println("Server starting on port 8080")
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Could not listen on %s: %v\n", srv.Addr, err)
		}
	}()

	// Create a channel to listen for system interrupts (Ctrl+C, etc.)
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)

	// Block until a signal is received
	<-quit
	fmt.Println("Shutting down server...")

	// Gracefully shutdown the server with a timeout of 5 seconds
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Stop cron jobs
	cronJobs.Stop()

	// Shutdown the server
	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("Server forced to shutdown: %v", err)
	}

	fmt.Println("Server exiting")
}
