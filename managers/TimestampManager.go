package managers

import (
	"fmt"
	"log"
	"strconv"

	"github.com/CalebRose/SimHockey/dbprovider"
	"github.com/CalebRose/SimHockey/repository"
	"github.com/CalebRose/SimHockey/structs"
)

// GetTimestamp -- Get the Timestamp
func GetTimestamp() structs.Timestamp {
	return repository.FindTimestamp()
}

func ShowGames() {
	db := dbprovider.GetInstance().GetDB()

	ts := GetTimestamp()
	// UpdateStandings
	// Update Season Stats
	gameDay := ts.GetGameDay()
	ts = UpdateStandings(ts, gameDay)
	UpdateSeasonStats(ts, gameDay)
	ts.ToggleGames(gameDay)
	RecoverPlayers()
	if ts.Week == 17 && gameDay == "B" {
		// If Week is 17, generate CHL conference tournament structure once the final games are complete
		if err := awardCompletedCollegeSeasonAchievements(db, ts.SeasonID); err != nil {
			log.Printf("achievement: college season achievements: %v", err)
		}
		champions, err := BackfillRegularConferenceChampions(db, ts.SeasonID)
		if err == nil {
			err = awardRegularConferenceChampions(db, champions)
		}
		if err != nil {
			log.Printf("achievement: regular-season conference champions: %v", err)
		}
		PrepareCollegeTournamentGamesFormat(db, ts)
		GenerateCollegeTournamentQuarterfinalsGames(db, ts)
	}
	if ts.Week == 18 && gameDay == "D" {
		// Final PHL games have been ran, prepare playoff structure
		PreparePHLPostSeasonGamesFormat(db, ts)
	}
	// Generate CHL Postseason playoff format
	if ts.Week == 19 && gameDay == "B" {
		// Update College Ranks First
		UpdateCollegeRankings(ts)
		PrepareCHLPostSeasonGamesFormat(db, ts)
	}

	if ts.Week > 19 {
		GenerateProPlayoffGames(db, ts)
	}

	// Save Timestamp
	repository.SaveTimestamp(ts, db)
}

func MoveUpWeek() structs.Timestamp {
	db := dbprovider.GetInstance().GetDB()
	ts := GetTimestamp()
	ts.MoveUpPhase()
	repository.SaveTimestamp(ts, db)

	if ts.Phase == 11 {
		// Generate Remaining OOC Games
		if err := GenerateOOCSchedule(); err != nil {
			fmt.Printf("Failed to generate OOC schedule: %v\n", err)
			ts.Phase--
			repository.SaveTimestamp(ts, db)
			return ts
		}
		// Generate Preseason Games
		GeneratePreseasonGames()
	}

	if ts.Phase < 12 {
		return ts
	}
	if ts.Phase < 30 && !ts.IsOffSeason {
		ResetCollegeStandingsRanks()
	}

	// Sync to Next Week
	RecoverPlayers()
	ts.SyncToNextWeek()

	if ts.Week == 20 {
		// Generate CHL Postseason tournament structure
		// PrepareCHLPostSeasonGamesFormat(db, ts)
		// Reset Progression flags
		ResetProgressionFlags()
	}
	if ts.Week > 18 {
		// Generate PHL Playoff Games
		GenerateProPlayoffGames(db, ts)
	}

	// Update College Ranks
	UpdateCollegeRankings(ts)

	if ts.Week < 21 && !ts.CollegeSeasonOver && !ts.IsOffSeason && !ts.IsPreseason {
		if ts.Week == 1 {
			GeneratePreseasonPoll(ts)
		} else {
			SyncCollegePollSubmissionForCurrentWeek(uint(ts.Week), uint(ts.WeekID), uint(ts.SeasonID))
			ts.TogglePollRan()
		}
	}
	if ts.Week > 15 {
		SyncExtensionOffers()
	}

	// Run Progressions
	if ts.NHLSeasonOver && ts.CollegeSeasonOver && ts.Week > 22 && !ts.ProgressedCollegePlayers && !ts.ProgressedProfessionalPlayers {
		GenerateWalkonCroots()
		ProfessionalProgressionMain()
		CollegeProgressionMain()
		ts.ProgressedCollegePlayers = true
		ts.ProgressedProfessionalPlayers = true
	}

	GenerateCHLTeamLetterGrades()
	GeneratePHLTeamLetterGrades()
	ts.CheckPreseasonStatus()
	// Save Timestamp
	repository.SaveTimestamp(ts, db)

	return ts
}

func ResetCollegeStandingsRanks() {
	db := dbprovider.GetInstance().GetDB()
	ts := GetTimestamp()
	seasonID := strconv.Itoa(int(ts.SeasonID))
	db.Model(&structs.CollegeStandings{}).Where("season_id = ?", seasonID).Update("rank", 0)
}
