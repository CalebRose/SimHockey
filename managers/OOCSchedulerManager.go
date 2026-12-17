package managers

import (
	"errors"
	"fmt"
	"math/rand"
	"strconv"
	"time"

	util "github.com/CalebRose/SimHockey/_util"
	"github.com/CalebRose/SimHockey/dbprovider"
	"github.com/CalebRose/SimHockey/repository"
	"github.com/CalebRose/SimHockey/structs"
	"gorm.io/gorm"
)

var errInvalidOOCScheduleData = errors.New("invalid OOC scheduling data")

const (
	firstOOCWeek uint = 1
	lastOOCWeek  uint = 17
)

type teamPair struct {
	first  uint
	second uint
}

type matchupRecord struct {
	games          int
	firstTeamHome  int
	secondTeamHome int
}

func makeTeamPair(teamID, opponentID uint) teamPair {
	if teamID < opponentID {
		return teamPair{first: teamID, second: opponentID}
	}
	return teamPair{first: opponentID, second: teamID}
}

func maxMatchups(team, opponent structs.CollegeTeam) int {
	if team.ConferenceID == 7 && opponent.ConferenceID == 7 {
		return 8
	}
	return 2
}

func canScheduleMatchup(team, opponent structs.CollegeTeam, history map[teamPair]matchupRecord, reserved map[teamPair]int, allowRematches bool) bool {
	if team.ConferenceID == opponent.ConferenceID && team.ConferenceID != 7 {
		return false
	}
	pair := makeTeamPair(team.ID, opponent.ID)
	played := history[pair].games + reserved[pair]
	if played >= maxMatchups(team, opponent) {
		return false
	}
	return allowRematches || played == 0
}

func reserveInvitationalMatchups(teams []structs.CollegeTeam, reserved map[teamPair]int) {
	for i := 0; i < len(teams); i++ {
		for j := i + 1; j < len(teams); j++ {
			reserved[makeTeamPair(teams[i].ID, teams[j].ID)]++
		}
	}
}

func recordMatchup(homeTeamID, awayTeamID uint, history map[teamPair]matchupRecord) {
	pair := makeTeamPair(homeTeamID, awayTeamID)
	record := history[pair]
	record.games++
	if homeTeamID == pair.first {
		record.firstTeamHome++
	} else {
		record.secondTeamHome++
	}
	history[pair] = record
}

func balanceMatchupHomeAway(game *structs.CollegeGame, history map[teamPair]matchupRecord) {
	pair := makeTeamPair(game.HomeTeamID, game.AwayTeamID)
	record := history[pair]
	if record.firstTeamHome == record.secondTeamHome {
		return
	}

	desiredHomeID := pair.first
	if record.firstTeamHome > record.secondTeamHome {
		desiredHomeID = pair.second
	}
	if game.HomeTeamID == desiredHomeID {
		return
	}

	game.HomeTeamID, game.AwayTeamID = game.AwayTeamID, game.HomeTeamID
	game.HomeTeam, game.AwayTeam = game.AwayTeam, game.HomeTeam
	game.HomeTeamCoach, game.AwayTeamCoach = game.AwayTeamCoach, game.HomeTeamCoach
}

func chooseHomeAway(team, opponent structs.CollegeTeam, isUserTeam map[uint]bool, homeGamesByTeam, awayGamesByTeam map[uint]int, history map[teamPair]matchupRecord) (structs.CollegeTeam, structs.CollegeTeam) {
	pair := makeTeamPair(team.ID, opponent.ID)
	record := history[pair]
	if record.firstTeamHome < record.secondTeamHome {
		if team.ID == pair.first {
			return team, opponent
		}
		return opponent, team
	}
	if record.secondTeamHome < record.firstTeamHome {
		if team.ID == pair.second {
			return team, opponent
		}
		return opponent, team
	}

	if isUserTeam[team.ID] && !isUserTeam[opponent.ID] {
		if homeGamesByTeam[team.ID] <= awayGamesByTeam[team.ID] {
			return team, opponent
		}
		return opponent, team
	}
	if !isUserTeam[team.ID] && isUserTeam[opponent.ID] {
		if homeGamesByTeam[opponent.ID] <= awayGamesByTeam[opponent.ID] {
			return opponent, team
		}
		return team, opponent
	}

	teamHomeDeficit := homeGamesByTeam[team.ID] - awayGamesByTeam[team.ID]
	opponentHomeDeficit := homeGamesByTeam[opponent.ID] - awayGamesByTeam[opponent.ID]
	if teamHomeDeficit < opponentHomeDeficit {
		return team, opponent
	}
	if teamHomeDeficit > opponentHomeDeficit {
		return opponent, team
	}
	if rand.Intn(2) == 0 {
		return team, opponent
	}
	return opponent, team
}

func GeneratePermanentInvitationals(ts structs.Timestamp) {
	db := dbprovider.GetInstance().GetDB()
	seasonID := ts.SeasonID
	collegeTeams := GetAllCollegeTeams()
	collegeTeamMap := MakeCollegeTeamMap(collegeTeams)
	arenas := repository.FindAllArenas(repository.ArenaQuery{})
	arenaMap := MakeArenaMap(arenas)
	baseID := repository.FindLatestCHLGameID() + 1
	collegeGamesBatch := []structs.CollegeGame{}
	collegeStandings := repository.FindAllCollegeStandings(repository.StandingsQuery{SeasonID: strconv.Itoa(int(seasonID))})
	standingsMap := MakeCollegeStandingsMap(collegeStandings)

	hockeyInvitationals := repository.FindInvitationalRecords(repository.SchedulerQuery{})

	mk := func(id uint, invId uint8, title string, week int, winningGameID, losingGameID uint, hoa string, arena structs.Arena) structs.CollegeGame {
		return structs.CollegeGame{
			Model:          gorm.Model{ID: id},
			IsInvitational: true,
			InvitationalID: invId,
			LosingGameID:   losingGameID,
			LosingGameHOA:  hoa,
			BaseGame: structs.BaseGame{
				GameTitle:     title,
				SeasonID:      seasonID,
				WeekID:        util.GetWeekID(seasonID, uint(week)),
				Week:          week,
				IsNeutralSite: true,
				LeagueID:      1,
				ArenaID:       arena.ID,
				Arena:         arena.Name,
				City:          arena.City,
				State:         arena.State,
				Country:       arena.Country,
				NextGameID:    winningGameID,
				NextGameHOA:   hoa,
			},
		}
	}

	for _, invitational := range hockeyInvitationals {
		if invitational.ID != 1 && invitational.ID != 3 {
			continue
		}
		if !isOOCScheduleWeek(int(invitational.Week)) {
			fmt.Printf("Skipping %s Invitational: week %d is outside the regular season range %d-%d.\n",
				invitational.Name, invitational.Week, firstOOCWeek, lastOOCWeek)
			continue
		}
		participatingArena := arenaMap[uint(invitational.ArenaID)]

		participatingTeams := []structs.CollegeTeam{}
		switch invitational.ID {
		case 1:
			bostonU := collegeTeamMap[11]
			bostonCollege := collegeTeamMap[10]
			harvard := collegeTeamMap[23]
			northeastern := collegeTeamMap[43]
			participatingTeams = append(participatingTeams, bostonU, bostonCollege, harvard, northeastern)
		case 3:
			UConn := collegeTeamMap[18]
			quinnipiac := collegeTeamMap[51]
			sacredHeart := collegeTeamMap[55]
			yale := collegeTeamMap[64]
			participatingTeams = append(participatingTeams, UConn, quinnipiac, sacredHeart, yale)
		}

		ShuffleTeams(participatingTeams)

		// Game 1
		game1 := mk(baseID, uint8(invitational.ID), fmt.Sprintf("%d %s - Game 1", ts.Season, invitational.Name), int(invitational.Week), baseID+2, baseID+3, "h", participatingArena)
		game1.HomeTeam = participatingTeams[0].Abbreviation
		game1.HomeTeamID = participatingTeams[0].ID
		game1.HomeTeamCoach = participatingTeams[0].Coach
		game1.HomeTeamRank = standingsMap[participatingTeams[0].ID].Rank
		game1.AwayTeam = participatingTeams[1].Abbreviation
		game1.AwayTeamID = participatingTeams[1].ID
		game1.AwayTeamCoach = participatingTeams[1].Coach
		game1.AwayTeamRank = standingsMap[participatingTeams[1].ID].Rank
		game1.GameDay = "B"
		// Game 2
		game2 := mk(baseID+1, uint8(invitational.ID), fmt.Sprintf("%d %s - Game 2", ts.Season, invitational.Name), int(invitational.Week), baseID+2, baseID+3, "a", participatingArena)
		game2.HomeTeam = participatingTeams[2].Abbreviation
		game2.HomeTeamID = participatingTeams[2].ID
		game2.HomeTeamCoach = participatingTeams[2].Coach
		game2.HomeTeamRank = standingsMap[participatingTeams[2].ID].Rank
		game2.AwayTeam = participatingTeams[3].Abbreviation
		game2.AwayTeamID = participatingTeams[3].ID
		game2.AwayTeamCoach = participatingTeams[3].Coach
		game2.AwayTeamRank = standingsMap[participatingTeams[3].ID].Rank
		game2.GameDay = "B"
		// Finals Game
		finals := mk(baseID+2, uint8(invitational.ID), fmt.Sprintf("%d %s - Finals", ts.Season, invitational.Name), int(invitational.Week), 0, 0, "", participatingArena)
		finals.GameDay = "C"
		// Consolidation Game
		consolation := mk(baseID+3, uint8(invitational.ID), fmt.Sprintf("%d %s - Consolation", ts.Season, invitational.Name), int(invitational.Week), 0, 0, "", participatingArena)
		consolation.GameDay = "C"

		collegeGamesBatch = append(collegeGamesBatch, game1, game2, finals, consolation)

		// Iterate BaseID
		baseID = baseID + 4
	}

	repository.CreateCHLGamesRecordsBatch(db, collegeGamesBatch, 20)
}

func GenerateOOCSchedule() error {
	db := dbprovider.GetInstance().GetDB()
	ts := GetTimestamp()
	seasonID := strconv.Itoa(int(ts.SeasonID))
	collegeTeams := repository.FindAllCollegeTeams(repository.TeamClauses{LeagueID: "1"})

	maxAttempts := 5000
	var matchesToUpload []structs.CollegeGame
	var invitationalReqs []structs.HockeyInvitationalRequest
	var generationErr error

	// Try multiple times to generate a complete schedule
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		matchesToUpload, invitationalReqs, generationErr = attemptGenerateOOCSchedule(ts, seasonID, collegeTeams)
		if generationErr == nil {
			fmt.Printf("Successfully generated OOC schedule on attempt %d with %d matches.\n", attempt, len(matchesToUpload))
			break
		}
		if errors.Is(generationErr, errInvalidOOCScheduleData) {
			return generationErr
		}
		if attempt < maxAttempts {
			fmt.Printf("Attempt %d failed: %v. Retrying...\n", attempt, generationErr)
		} else {
			return fmt.Errorf("failed to generate complete OOC schedule after %d attempts: %w", maxAttempts, generationErr)
		}
	}

	return db.Transaction(func(tx *gorm.DB) error {
		if err := repository.CreateCHLGamesRecordsBatch(tx, matchesToUpload, 200); err != nil {
			return fmt.Errorf("saving generated OOC games: %w", err)
		}
		if err := repository.CreateInvitationalRecordsBatch(tx, invitationalReqs, 20); err != nil {
			return fmt.Errorf("saving generated invitational requests: %w", err)
		}
		return nil
	})
}

func attemptGenerateOOCSchedule(ts structs.Timestamp, seasonID string, collegeTeams []structs.CollegeTeam) ([]structs.CollegeGame, []structs.HockeyInvitationalRequest, error) {
	maxNumberOfGamesPerTeam := 34
	oocWeeks := []uint{17, 16, 15, 14, 13, 12, 11, 10, 9, 8, 7, 6, 5, 4, 3, 2, 1} // Schedule backwards: fill constrained weeks (7-15) first
	timeSlots := []string{"A", "B"}
	sID := ts.SeasonID
	baseID := repository.FindLatestCHLGameID() + 1
	// Initialize tracking maps
	collegeTeamMap := MakeCollegeTeamMap(collegeTeams)
	remainingGamesLeftByTeam := make(map[uint]int)
	timeSlotMap := make(map[uint]map[uint]map[string]bool)
	homeGamesByTeam := make(map[uint]int)
	awayGamesByTeam := make(map[uint]int)
	matchupHistory := make(map[teamPair]matchupRecord)
	reservedMatchups := make(map[teamPair]int)
	// Count the number of games per week and time slot to ensure we are filling them correctly
	weekTimeSlotCounts := make(map[uint]map[string]int)
	numberOfGamesExpectedPerSlot := len(collegeTeams) / 2 // Each game has 2 teams
	gamesScheduledPerTeam := make(map[uint]int)
	// Process existing matches to update counters
	allActiveGames := repository.FindCollegeGames(repository.GamesClauses{SeasonID: seasonID})
	arenas := repository.FindAllArenas(repository.ArenaQuery{})
	arenaMap := MakeArenaMap(arenas)
	gamesToUpload := []structs.CollegeGame{}
	mk := func(id uint, invId uint8, title string, week int, isNeutralSite bool, arena structs.Arena) structs.CollegeGame {
		return structs.CollegeGame{
			ID:             id,
			IsInvitational: true,
			InvitationalID: invId,
			LosingGameID:   0,
			LosingGameHOA:  "",
			GameTitle:      title,
			SeasonID:       sID,
			WeekID:         util.GetWeekID(sID, uint(week)),
			Week:           week,
			IsNeutralSite:  isNeutralSite,
			LeagueID:       1,
			ArenaID:        arena.ID,
			Arena:          arena.Name,
			City:           arena.City,
			State:          arena.State,
			Country:        arena.Country,
			NextGameID:     0,
			NextGameHOA:    "",
		}
	}

	// Create a map to track user vs AI teams
	isUserTeam := make(map[uint]bool)
	for _, team := range collegeTeams {
		remainingGamesLeftByTeam[team.ID] = maxNumberOfGamesPerTeam
		timeSlotMap[team.ID] = make(map[uint]map[string]bool)
		homeGamesByTeam[team.ID] = 0
		awayGamesByTeam[team.ID] = 0
		// Assume teams with a coach are user teams
		isUserTeam[team.ID] = team.IsUserCoached
	}

	// Check all active games to ensure no team is scheduled twice in the same timeslot
	// teamSlotSeen: teamID -> "week:timeSlot" -> matchID
	teamSlotSeen := make(map[uint]map[string]uint)
	for _, match := range allActiveGames {
		if match.IsPreseason || !isOOCScheduleWeek(match.Week) {
			continue
		}
		if match.AwayTeamID == 0 && match.HomeTeamID == 0 {
			continue
		}
		if weekTimeSlotCounts[uint(match.Week)] == nil {
			weekTimeSlotCounts[uint(match.Week)] = make(map[string]int)
		}
		weekTimeSlotCounts[uint(match.Week)][match.GameDay]++
		slotKey := fmt.Sprintf("%d:%s", match.Week, match.GameDay)
		for _, teamID := range []uint{match.HomeTeamID, match.AwayTeamID} {
			if teamSlotSeen[teamID] == nil {
				teamSlotSeen[teamID] = make(map[string]uint)
			}
			if firstMatchID, exists := teamSlotSeen[teamID][slotKey]; exists {
				fmt.Printf("DOUBLE-SCHEDULED: TeamID %d appears in Week %d TimeSlot %s in both MatchID %d and MatchID %d\n",
					teamID, match.Week, match.GameDay, firstMatchID, match.ID)
			} else {
				teamSlotSeen[teamID][slotKey] = match.ID
			}
		}
	}

	for _, game := range allActiveGames {
		if game.IsPreseason || !isOOCScheduleWeek(game.Week) || (game.AwayTeamID == 0 && game.HomeTeamID == 0) {
			continue
		}
		// Initialize nested maps if needed, guarding against team IDs not present in collegeTeams
		if timeSlotMap[game.HomeTeamID] == nil {
			timeSlotMap[game.HomeTeamID] = make(map[uint]map[string]bool)
		}
		if timeSlotMap[game.HomeTeamID][uint(game.Week)] == nil {
			timeSlotMap[game.HomeTeamID][uint(game.Week)] = make(map[string]bool)
		}
		if timeSlotMap[game.AwayTeamID] == nil {
			timeSlotMap[game.AwayTeamID] = make(map[uint]map[string]bool)
		}
		if timeSlotMap[game.AwayTeamID][uint(game.Week)] == nil {
			timeSlotMap[game.AwayTeamID][uint(game.Week)] = make(map[string]bool)
		}

		if countsTowardGameLimit(game.GameDay) {
			gamesScheduledPerTeam[game.HomeTeamID]++
			gamesScheduledPerTeam[game.AwayTeamID]++
		}

		// Mark time slots as occupied
		timeSlotMap[game.HomeTeamID][uint(game.Week)][game.GameDay] = true
		timeSlotMap[game.AwayTeamID][uint(game.Week)][game.GameDay] = true
		recordMatchup(game.HomeTeamID, game.AwayTeamID, matchupHistory)

		// Update remaining games and home/away counts
		if countsTowardGameLimit(game.GameDay) {
			remainingGamesLeftByTeam[game.HomeTeamID]--
			remainingGamesLeftByTeam[game.AwayTeamID]--
		}
		homeGamesByTeam[game.HomeTeamID]++
		awayGamesByTeam[game.AwayTeamID]++
	}

	/* Handle Invitational Requests */
	invitationalRequests := repository.FindInvitationalRequestRecords(repository.SchedulerQuery{SeasonID: seasonID})
	hockeyInvitationals := repository.FindInvitationalRecords(repository.SchedulerQuery{})
	invitationalByID := make(map[uint]structs.HockeyInvitational, len(hockeyInvitationals))
	for _, invitational := range hockeyInvitationals {
		invitationalByID[invitational.ID] = invitational
	}
	invitationalMap := make(map[uint][]structs.HockeyInvitationalRequest)
	for _, request := range invitationalRequests {
		if !request.IsApproved {
			continue
		}
		invitational, exists := invitationalByID[request.InvitationalID]
		if !exists {
			return nil, nil, fmt.Errorf("%w: approved request %d references unknown invitational %d",
				errInvalidOOCScheduleData, request.ID, request.InvitationalID)
		}
		if invitational.ID == 1 || invitational.ID == 3 {
			continue
		}
		team, exists := collegeTeamMap[request.TeamID]
		if !exists {
			return nil, nil, fmt.Errorf("%w: approved request %d references unknown team %d",
				errInvalidOOCScheduleData, request.ID, request.TeamID)
		}
		if request.ConferenceID != uint(team.ConferenceID) {
			return nil, nil, fmt.Errorf("%w: approved request %d has conference %d, but team %d belongs to conference %d",
				errInvalidOOCScheduleData,
				request.ID, request.ConferenceID, team.ID, team.ConferenceID)
		}
		for _, existing := range invitationalMap[request.InvitationalID] {
			if existing.TeamID == request.TeamID {
				return nil, nil, fmt.Errorf("%w: duplicate approved request for team %d in invitational %d",
					errInvalidOOCScheduleData, request.TeamID, request.InvitationalID)
			}
			if team.ConferenceID != 7 && existing.ConferenceID == request.ConferenceID {
				return nil, nil, fmt.Errorf("%w: approved requests for invitational %d contain multiple teams from conference %d",
					errInvalidOOCScheduleData, request.InvitationalID, request.ConferenceID)
			}
		}
		invitationalMap[request.InvitationalID] = append(invitationalMap[request.InvitationalID], request)
	}
	invitationalsToUpload := []structs.HockeyInvitationalRequest{}

	// Fill supported invitationals only with teams that can play every required slot.
	for _, invitational := range hockeyInvitationals {
		if invitational.ID == 1 || invitational.ID == 3 {
			continue
		}
		if invitational.TotalTeams != 4 {
			fmt.Printf("Skipping %s Invitational: the OOC scheduler supports exactly four teams, got %d.\n",
				invitational.Name, invitational.TotalTeams)
			continue
		}
		if !isOOCScheduleWeek(int(invitational.Week)) {
			return nil, nil, fmt.Errorf("%w: invitational %d has week %d outside the regular season range %d-%d",
				errInvalidOOCScheduleData, invitational.ID, invitational.Week, firstOOCWeek, lastOOCWeek)
		}
		if hasScheduledInvitational(allActiveGames, invitational.ID, sID) {
			continue
		}
		requests := invitationalMap[invitational.ID]
		if len(requests) > int(invitational.TotalTeams) {
			return nil, nil, fmt.Errorf("%w: invitational %d has %d accepted teams but capacity is %d",
				errInvalidOOCScheduleData, invitational.ID, len(requests), invitational.TotalTeams)
		}

		currentTeams := make(map[uint]bool)
		currentParticipatingConferences := make(map[uint]bool)
		participatingTeams := make([]structs.CollegeTeam, 0, invitational.TotalTeams)
		invalidAcceptedMatchup := false
		for _, request := range requests {
			team := collegeTeamMap[request.TeamID]
			currentTeams[request.TeamID] = true
			for _, existingTeam := range participatingTeams {
				if !canScheduleMatchup(team, existingTeam, matchupHistory, reservedMatchups, true) {
					invalidAcceptedMatchup = true
					break
				}
			}
			participatingTeams = append(participatingTeams, team)
			if request.ConferenceID != 7 {
				currentParticipatingConferences[request.ConferenceID] = true
			}
		}
		if invalidAcceptedMatchup {
			fmt.Printf("Skipping %s Invitational: accepted teams cannot be matched within the season matchup limits.\n",
				invitational.Name)
			continue
		}

		shuffledTeams := ShuffleTeams(collegeTeams)
		additionalRequests := []structs.HockeyInvitationalRequest{}

		for _, team := range shuffledTeams {
			if len(requests)+len(additionalRequests) == int(invitational.TotalTeams) {
				break
			}
			if team.IsUserCoached || currentTeams[team.ID] || remainingGamesLeftByTeam[team.ID] < 2 {
				continue
			}
			if team.ConferenceID != 7 && currentParticipatingConferences[uint(team.ConferenceID)] {
				continue
			}
			if !isTeamAvailableForInvitational(timeSlotMap, team.ID, uint(invitational.Week)) {
				continue
			}
			canJoin := true
			for _, existingTeam := range participatingTeams {
				if !canScheduleMatchup(team, existingTeam, matchupHistory, reservedMatchups, true) {
					canJoin = false
					break
				}
			}
			if !canJoin {
				continue
			}
			currentTeams[team.ID] = true
			participatingTeams = append(participatingTeams, team)
			if team.ConferenceID != 7 {
				currentParticipatingConferences[uint(team.ConferenceID)] = true
			}
			additionalRequests = append(additionalRequests, structs.HockeyInvitationalRequest{
				InvitationalID: invitational.ID,
				TeamID:         team.ID,
				ConferenceID:   uint(team.ConferenceID),
				IsAccepted:     true,
				IsApproved:     true,
				SeasonID:       sID,
			})
		}
		if len(requests)+len(additionalRequests) != int(invitational.TotalTeams) {
			fmt.Printf("Skipping %s Invitational: only %d of %d eligible teams are available.\n",
				invitational.Name, len(requests)+len(additionalRequests), invitational.TotalTeams)
			continue
		}
		invalidAcceptedTeam := false
		for _, request := range requests {
			if remainingGamesLeftByTeam[request.TeamID] < 2 ||
				!isTeamAvailableForInvitational(timeSlotMap, request.TeamID, uint(invitational.Week)) {
				invalidAcceptedTeam = true
				break
			}
		}
		if invalidAcceptedTeam || len(requests)+len(additionalRequests) != int(invitational.TotalTeams) {
			fmt.Printf("Skipping %s Invitational: an accepted team is unavailable in week %d or is at its game limit.\n",
				invitational.Name, invitational.Week)
			continue
		}
		for _, request := range append(append([]structs.HockeyInvitationalRequest{}, requests...), additionalRequests...) {
			if timeSlotMap[request.TeamID][uint(invitational.Week)] == nil {
				timeSlotMap[request.TeamID][uint(invitational.Week)] = make(map[string]bool)
			}
			timeSlotMap[request.TeamID][uint(invitational.Week)]["A"] = true
			timeSlotMap[request.TeamID][uint(invitational.Week)]["B"] = true
			timeSlotMap[request.TeamID][uint(invitational.Week)]["C"] = true
			remainingGamesLeftByTeam[request.TeamID] -= 2
		}
		reserveInvitationalMatchups(participatingTeams, reservedMatchups)
		invitationalMap[invitational.ID] = append(requests, additionalRequests...)
		invitationalsToUpload = append(invitationalsToUpload, additionalRequests...)
	}

	// Populate Games for each invitational now that there are enough participating teams
	// Iterate over each invitational to make sure there are enough teams participating
	for _, invitational := range hockeyInvitationals {
		// Bean Pot & Lake Placid Invitationals are handled separately in the offseason, just skip over
		if invitational.ID == 1 || invitational.ID == 3 {
			continue
		}
		if invitational.TotalTeams != 4 || hasScheduledInvitational(allActiveGames, invitational.ID, sID) {
			continue
		}
		requests := invitationalMap[invitational.ID]
		// No Need to Add More Teams to Invitationals
		if len(requests) != int(invitational.TotalTeams) {
			continue
		}

		participatingTeams := []structs.CollegeTeam{}
		for _, request := range requests {
			participatingTeams = append(participatingTeams, collegeTeamMap[request.TeamID])
		}

		participatingTeams = ShuffleTeams(participatingTeams)
		participatingArena, exists := arenaMap[uint(invitational.ArenaID)]
		if !exists {
			return nil, nil, fmt.Errorf("%w: invitational %d references unknown arena %d",
				errInvalidOOCScheduleData, invitational.ID, invitational.ArenaID)
		}

		// Game 1
		game1 := mk(baseID, uint8(invitational.ID), fmt.Sprintf("%d %s - Game 1", ts.Season, invitational.Name), int(invitational.Week), true, participatingArena)
		game1.HomeTeam = participatingTeams[0].Abbreviation
		game1.HomeTeamID = participatingTeams[0].ID
		game1.HomeTeamCoach = participatingTeams[0].Coach
		game1.AwayTeam = participatingTeams[1].Abbreviation
		game1.AwayTeamID = participatingTeams[1].ID
		game1.AwayTeamCoach = participatingTeams[1].Coach
		game1.GameDay = "A"
		balanceMatchupHomeAway(&game1, matchupHistory)

		if timeSlotMap[game1.HomeTeamID][uint(game1.Week)] == nil {
			timeSlotMap[game1.HomeTeamID][uint(game1.Week)] = make(map[string]bool)
		}
		if timeSlotMap[game1.AwayTeamID][uint(game1.Week)] == nil {
			timeSlotMap[game1.AwayTeamID][uint(game1.Week)] = make(map[string]bool)
		}

		timeSlotMap[game1.HomeTeamID][uint(game1.Week)][game1.GameDay] = true
		timeSlotMap[game1.AwayTeamID][uint(game1.Week)][game1.GameDay] = true

		homeGamesByTeam[game1.HomeTeamID]++
		awayGamesByTeam[game1.AwayTeamID]++

		recordMatchup(game1.HomeTeamID, game1.AwayTeamID, matchupHistory)

		// Game 2
		game2 := mk(baseID+1, uint8(invitational.ID), fmt.Sprintf("%d %s - Game 2", ts.Season, invitational.Name), int(invitational.Week), true, participatingArena)
		game2.HomeTeam = participatingTeams[2].Abbreviation
		game2.HomeTeamID = participatingTeams[2].ID
		game2.HomeTeamCoach = participatingTeams[2].Coach
		game2.AwayTeam = participatingTeams[3].Abbreviation
		game2.AwayTeamID = participatingTeams[3].ID
		game2.AwayTeamCoach = participatingTeams[3].Coach
		game2.GameDay = "A"
		balanceMatchupHomeAway(&game2, matchupHistory)

		if timeSlotMap[game2.HomeTeamID][uint(game2.Week)] == nil {
			timeSlotMap[game2.HomeTeamID][uint(game2.Week)] = make(map[string]bool)
		}
		if timeSlotMap[game2.AwayTeamID][uint(game2.Week)] == nil {
			timeSlotMap[game2.AwayTeamID][uint(game2.Week)] = make(map[string]bool)
		}

		timeSlotMap[game2.HomeTeamID][uint(game2.Week)][game2.GameDay] = true
		timeSlotMap[game2.AwayTeamID][uint(game2.Week)][game2.GameDay] = true

		homeGamesByTeam[game2.HomeTeamID]++
		awayGamesByTeam[game2.AwayTeamID]++

		recordMatchup(game2.HomeTeamID, game2.AwayTeamID, matchupHistory)

		// Game 3
		game3 := mk(baseID+2, uint8(invitational.ID), fmt.Sprintf("%d %s - Game 3", ts.Season, invitational.Name), int(invitational.Week), true, participatingArena)
		game3.HomeTeam = participatingTeams[3].Abbreviation
		game3.HomeTeamID = participatingTeams[3].ID
		game3.HomeTeamCoach = participatingTeams[3].Coach
		game3.AwayTeam = participatingTeams[0].Abbreviation
		game3.AwayTeamID = participatingTeams[0].ID
		game3.AwayTeamCoach = participatingTeams[0].Coach
		game3.GameDay = "B"
		balanceMatchupHomeAway(&game3, matchupHistory)

		if timeSlotMap[game3.HomeTeamID][uint(game3.Week)] == nil {
			timeSlotMap[game3.HomeTeamID][uint(game3.Week)] = make(map[string]bool)
		}
		if timeSlotMap[game3.AwayTeamID][uint(game3.Week)] == nil {
			timeSlotMap[game3.AwayTeamID][uint(game3.Week)] = make(map[string]bool)
		}

		timeSlotMap[game3.HomeTeamID][uint(game3.Week)][game3.GameDay] = true
		timeSlotMap[game3.AwayTeamID][uint(game3.Week)][game3.GameDay] = true

		homeGamesByTeam[game3.HomeTeamID]++
		awayGamesByTeam[game3.AwayTeamID]++

		recordMatchup(game3.HomeTeamID, game3.AwayTeamID, matchupHistory)

		// Game 4
		game4 := mk(baseID+3, uint8(invitational.ID), fmt.Sprintf("%d %s - Game 4", ts.Season, invitational.Name), int(invitational.Week), true, participatingArena)
		game4.HomeTeam = participatingTeams[1].Abbreviation
		game4.HomeTeamID = participatingTeams[1].ID
		game4.HomeTeamCoach = participatingTeams[1].Coach
		game4.AwayTeam = participatingTeams[2].Abbreviation
		game4.AwayTeamID = participatingTeams[2].ID
		game4.AwayTeamCoach = participatingTeams[2].Coach
		game4.GameDay = "B"
		balanceMatchupHomeAway(&game4, matchupHistory)

		if timeSlotMap[game4.HomeTeamID][uint(game4.Week)] == nil {
			timeSlotMap[game4.HomeTeamID][uint(game4.Week)] = make(map[string]bool)
		}
		if timeSlotMap[game4.AwayTeamID][uint(game4.Week)] == nil {
			timeSlotMap[game4.AwayTeamID][uint(game4.Week)] = make(map[string]bool)
		}

		timeSlotMap[game4.HomeTeamID][uint(game4.Week)][game4.GameDay] = true
		timeSlotMap[game4.AwayTeamID][uint(game4.Week)][game4.GameDay] = true

		homeGamesByTeam[game4.HomeTeamID]++
		awayGamesByTeam[game4.AwayTeamID]++

		recordMatchup(game4.HomeTeamID, game4.AwayTeamID, matchupHistory)

		// Game 5
		game5 := mk(baseID+4, uint8(invitational.ID), fmt.Sprintf("%d %s - Game 5", ts.Season, invitational.Name), int(invitational.Week), true, participatingArena)
		game5.HomeTeam = participatingTeams[0].Abbreviation
		game5.HomeTeamID = participatingTeams[0].ID
		game5.HomeTeamCoach = participatingTeams[0].Coach
		game5.AwayTeam = participatingTeams[2].Abbreviation
		game5.AwayTeamID = participatingTeams[2].ID
		game5.AwayTeamCoach = participatingTeams[2].Coach
		game5.GameDay = "C"
		balanceMatchupHomeAway(&game5, matchupHistory)

		if timeSlotMap[game5.HomeTeamID][uint(game5.Week)] == nil {
			timeSlotMap[game5.HomeTeamID][uint(game5.Week)] = make(map[string]bool)
		}
		if timeSlotMap[game5.AwayTeamID][uint(game5.Week)] == nil {
			timeSlotMap[game5.AwayTeamID][uint(game5.Week)] = make(map[string]bool)
		}

		timeSlotMap[game5.HomeTeamID][uint(game5.Week)][game5.GameDay] = true
		timeSlotMap[game5.AwayTeamID][uint(game5.Week)][game5.GameDay] = true

		// We do not go against the remaining game count for C Day games
		// remainingGamesLeftByTeam[game5.HomeTeamID]--
		// remainingGamesLeftByTeam[game5.AwayTeamID]--

		homeGamesByTeam[game5.HomeTeamID]++
		awayGamesByTeam[game5.AwayTeamID]++

		recordMatchup(game5.HomeTeamID, game5.AwayTeamID, matchupHistory)

		// Game 6
		game6 := mk(baseID+5, uint8(invitational.ID), fmt.Sprintf("%d %s - Game 6", ts.Season, invitational.Name), int(invitational.Week), true, participatingArena)
		game6.HomeTeam = participatingTeams[1].Abbreviation
		game6.HomeTeamID = participatingTeams[1].ID
		game6.HomeTeamCoach = participatingTeams[1].Coach
		game6.AwayTeam = participatingTeams[3].Abbreviation
		game6.AwayTeamID = participatingTeams[3].ID
		game6.AwayTeamCoach = participatingTeams[3].Coach
		game6.GameDay = "C"
		balanceMatchupHomeAway(&game6, matchupHistory)

		if timeSlotMap[game6.HomeTeamID][uint(game6.Week)] == nil {
			timeSlotMap[game6.HomeTeamID][uint(game6.Week)] = make(map[string]bool)
		}
		if timeSlotMap[game6.AwayTeamID][uint(game6.Week)] == nil {
			timeSlotMap[game6.AwayTeamID][uint(game6.Week)] = make(map[string]bool)
		}

		timeSlotMap[game6.HomeTeamID][uint(game6.Week)][game6.GameDay] = true
		timeSlotMap[game6.AwayTeamID][uint(game6.Week)][game6.GameDay] = true

		homeGamesByTeam[game6.HomeTeamID]++
		awayGamesByTeam[game6.AwayTeamID]++

		recordMatchup(game6.HomeTeamID, game6.AwayTeamID, matchupHistory)

		gamesToUpload = append(gamesToUpload, game1, game2, game3, game4, game5, game6)
		baseID += 6
	}

	// Iterate through each week and time slot
	for _, week := range oocWeeks {
		for _, timeSlot := range timeSlots {
			// Build list of available teams for this week/timeslot
			var availableTeams []structs.CollegeTeam
			for _, team := range collegeTeams {
				// Check if team needs games and has the time slot available
				if remainingGamesLeftByTeam[team.ID] > 0 {
					if timeSlotMap[team.ID][week] == nil || !timeSlotMap[team.ID][week][timeSlot] {
						availableTeams = append(availableTeams, team)
					}
				}
			}

			// Shuffle available teams for randomness
			availableTeams = ShuffleTeams(availableTeams)

			// Track which teams have been matched in this slot
			matchedInSlot := make(map[uint]bool)

			// Try to pair teams
			for i := 0; i < len(availableTeams); i++ {
				team := availableTeams[i]

				// Skip if already matched in this slot
				if matchedInSlot[team.ID] {
					continue
				}

				// Find an opponent
				opponentIndex := -1
				for j := i + 1; j < len(availableTeams); j++ {
					opponent := availableTeams[j]

					// Prefer a new opponent in the primary pass; cleanup may use permitted rematches.
					if !matchedInSlot[opponent.ID] &&
						remainingGamesLeftByTeam[opponent.ID] > 0 &&
						canScheduleMatchup(team, opponent, matchupHistory, nil, false) {
						opponentIndex = j
						break
					}
				}

				// If no opponent found, this attempt fails
				if opponentIndex == -1 {
					continue // Try next team
				}

				opponent := availableTeams[opponentIndex]

				homeTeam, awayTeam := chooseHomeAway(team, opponent, isUserTeam, homeGamesByTeam, awayGamesByTeam, matchupHistory)
				arena := arenaMap[uint(homeTeam.ArenaID)]

				// Create match
				match := structs.CollegeGame{
					BaseGame: structs.BaseGame{
						SeasonID:      ts.SeasonID,
						Week:          int(week),
						WeekID:        ts.WeekID + week,
						GameDay:       timeSlot,
						HomeTeamID:    homeTeam.ID,
						HomeTeam:      homeTeam.Abbreviation,
						HomeTeamCoach: homeTeam.Coach,
						ArenaID:       arena.ID,
						Arena:         arena.Name,
						City:          arena.City,
						State:         arena.State,
						AwayTeamID:    awayTeam.ID,
						AwayTeam:      awayTeam.Abbreviation,
						AwayTeamCoach: awayTeam.Coach,
						IsConference:  homeTeam.ConferenceID == awayTeam.ConferenceID && homeTeam.ConferenceID != 7,
					},
				}

				gamesToUpload = append(gamesToUpload, match)

				// Update tracking data
				matchedInSlot[team.ID] = true
				matchedInSlot[opponent.ID] = true

				if timeSlotMap[homeTeam.ID][week] == nil {
					timeSlotMap[homeTeam.ID][week] = make(map[string]bool)
				}
				if timeSlotMap[awayTeam.ID][week] == nil {
					timeSlotMap[awayTeam.ID][week] = make(map[string]bool)
				}

				timeSlotMap[homeTeam.ID][week][timeSlot] = true
				timeSlotMap[awayTeam.ID][week][timeSlot] = true

				remainingGamesLeftByTeam[homeTeam.ID]--
				remainingGamesLeftByTeam[awayTeam.ID]--

				homeGamesByTeam[homeTeam.ID]++
				awayGamesByTeam[awayTeam.ID]++

				recordMatchup(homeTeam.ID, awayTeam.ID, matchupHistory)
			}

			// Log teams that were available this slot but could not be paired
			for _, team := range availableTeams {
				if !matchedInSlot[team.ID] && remainingGamesLeftByTeam[team.ID] > 0 {
					fmt.Printf("Week %d, Slot %s: Could not schedule TeamID %d (%s)\n", week, timeSlot, team.ID, team.Abbreviation)
				}
			}
		}
	}

	// Cleanup pass permits repeat matchups up to the per-pair limits.
	fmt.Println("Starting cleanup scheduling pass for remaining unscheduled games...")
	for _, week := range oocWeeks {
		for _, timeSlot := range timeSlots {
			var cleanupAvailable []structs.CollegeTeam
			for _, team := range collegeTeams {
				if remainingGamesLeftByTeam[team.ID] > 0 {
					if timeSlotMap[team.ID][week] == nil || !timeSlotMap[team.ID][week][timeSlot] {
						cleanupAvailable = append(cleanupAvailable, team)
					}
				}
			}

			if len(cleanupAvailable) < 2 {
				continue
			}

			cleanupAvailable = ShuffleTeams(cleanupAvailable)
			cleanupMatchedInSlot := make(map[uint]bool)

			for i := 0; i < len(cleanupAvailable); i++ {
				team := cleanupAvailable[i]
				if cleanupMatchedInSlot[team.ID] {
					continue
				}

				opponentIndex := -1
				for j := i + 1; j < len(cleanupAvailable); j++ {
					opponent := cleanupAvailable[j]
					if !cleanupMatchedInSlot[opponent.ID] &&
						remainingGamesLeftByTeam[opponent.ID] > 0 &&
						canScheduleMatchup(team, opponent, matchupHistory, nil, true) {
						opponentIndex = j
						break
					}
				}

				if opponentIndex == -1 {
					continue
				}

				opponent := cleanupAvailable[opponentIndex]

				homeTeam, awayTeam := chooseHomeAway(team, opponent, isUserTeam, homeGamesByTeam, awayGamesByTeam, matchupHistory)
				arena := arenaMap[uint(homeTeam.ArenaID)]

				game := structs.CollegeGame{
					BaseGame: structs.BaseGame{
						SeasonID:      ts.SeasonID,
						Week:          int(week),
						WeekID:        ts.WeekID + week,
						GameDay:       timeSlot,
						HomeTeamID:    homeTeam.ID,
						HomeTeam:      homeTeam.Abbreviation,
						HomeTeamCoach: homeTeam.Coach,
						ArenaID:       arena.ID,
						Arena:         arena.Name,
						City:          arena.City,
						State:         arena.State,
						AwayTeamID:    awayTeam.ID,
						AwayTeam:      awayTeam.Abbreviation,
						AwayTeamCoach: awayTeam.Coach,
						IsConference:  homeTeam.ConferenceID == awayTeam.ConferenceID && homeTeam.ConferenceID != 7,
					},
				}

				gamesToUpload = append(gamesToUpload, game)

				cleanupMatchedInSlot[team.ID] = true
				cleanupMatchedInSlot[opponent.ID] = true

				if timeSlotMap[homeTeam.ID][week] == nil {
					timeSlotMap[homeTeam.ID][week] = make(map[string]bool)
				}
				if timeSlotMap[awayTeam.ID][week] == nil {
					timeSlotMap[awayTeam.ID][week] = make(map[string]bool)
				}

				timeSlotMap[homeTeam.ID][week][timeSlot] = true
				timeSlotMap[awayTeam.ID][week][timeSlot] = true

				remainingGamesLeftByTeam[homeTeam.ID]--
				remainingGamesLeftByTeam[awayTeam.ID]--

				homeGamesByTeam[homeTeam.ID]++
				awayGamesByTeam[awayTeam.ID]++

				recordMatchup(homeTeam.ID, awayTeam.ID, matchupHistory)

				fmt.Printf("Cleanup: Scheduled Week %d, Slot %s: TeamID %d (%s) vs TeamID %d (%s)\n",
					week, timeSlot, homeTeam.ID, homeTeam.Abbreviation, awayTeam.ID, awayTeam.Abbreviation)
			}
		}
	}

	// Validate the schedule - check if all teams that need OOC games got enough
	expectedGamesPerTeam := maxNumberOfGamesPerTeam

	for _, match := range gamesToUpload {
		if countsTowardGameLimit(match.GameDay) {
			gamesScheduledPerTeam[match.HomeTeamID]++
			gamesScheduledPerTeam[match.AwayTeamID]++
		}
	}

	// Count teams with insufficient games
	insufficientTeams := 0
	for _, team := range collegeTeams {
		if gamesScheduledPerTeam[team.ID] < expectedGamesPerTeam {
			insufficientTeams++
		}
	}

	for _, match := range gamesToUpload {
		if weekTimeSlotCounts[uint(match.Week)] == nil {
			weekTimeSlotCounts[uint(match.Week)] = make(map[string]int)
		}
		weekTimeSlotCounts[uint(match.Week)][match.GameDay]++
	}

	// Print out the distribution of games per week and time slot
	for week, slotCounts := range weekTimeSlotCounts {
		for slot, count := range slotCounts {
			fmt.Printf("Week %d, Time Slot %s: %d games scheduled (expected ~%d)\n", week, slot, count, numberOfGamesExpectedPerSlot)
		}
	}

	// If too many teams don't have enough games, consider this attempt failed
	// No, we need a perfect schedule generated.
	tolerance := 0
	if insufficientTeams > tolerance {
		return gamesToUpload, []structs.HockeyInvitationalRequest{}, fmt.Errorf("incomplete schedule: %d teams have insufficient games", insufficientTeams)
	}

	return gamesToUpload, invitationalsToUpload, nil
}

// ShuffleTeams randomizes the order of teams in a slice
func ShuffleTeams(teams []structs.CollegeTeam) []structs.CollegeTeam {
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	shuffled := make([]structs.CollegeTeam, len(teams))
	copy(shuffled, teams)
	rng.Shuffle(len(shuffled), func(i, j int) {
		shuffled[i], shuffled[j] = shuffled[j], shuffled[i]
	})
	return shuffled
}

func hasScheduledInvitational(games []structs.CollegeGame, invitationalID uint, seasonID uint) bool {
	for _, game := range games {
		if game.IsInvitational && uint(game.InvitationalID) == invitationalID && game.SeasonID == seasonID {
			return true
		}
	}
	return false
}

func isTeamAvailableForInvitational(timeSlotMap map[uint]map[uint]map[string]bool, teamID uint, week uint) bool {
	weekSlots := timeSlotMap[teamID][week]
	return !weekSlots["A"] && !weekSlots["B"] && !weekSlots["C"]
}

func countsTowardGameLimit(gameDay string) bool {
	return gameDay != "C"
}

func isOOCScheduleWeek(week int) bool {
	return week >= int(firstOOCWeek) && week <= int(lastOOCWeek)
}
