package managers

import (
	"log"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/CalebRose/SimHockey/dbprovider"
	"github.com/CalebRose/SimHockey/repository"
	"github.com/CalebRose/SimHockey/structs"
)

func HandlePostSeasonMigration() {
	db := dbprovider.GetInstance().GetDB()
	ts := GetTimestamp()
	if ts.Week < 22 || !ts.CollegeSeasonOver || !ts.NHLSeasonOver {
		return
	}
	if err := HandlePostSeasonAchievements(ts); err != nil {
		log.Printf("achievement: postseason season %d: %v", ts.SeasonID, err)
	}
	HandleRecruitingTables()
	HandleTransferPortalTables()
	HandleDraftTables()
	HandleTeamProfileValues(ts)
	HandleRecruitingTeamProfileReset()
	ts.MoveUpSeason()
	ImportDraftPicksForSeason(ts.SeasonID+5, ts.Season+5)
	GenerateStandingsForNewSeason(ts)
	// SimCHL Conference Schedule
	GenerateSimCHLConferenceSchedules(ts)
	// Canadian Hockey League Schedule
	GenerateCanadianHockeySchedule(ts)

	// Generate Beanpot and Lake Placid Invitationals
	GeneratePermanentInvitationals(ts)

	// Generate PHL Season Schedule
	GeneratePHLSeasonSchedule()

	GenerateCroots()

	repository.SaveTimestamp(ts, db)
}

func HandleRecruitingTables() {
	db := dbprovider.GetInstance().GetDB()
	recruitProfileModel := structs.RecruitPlayerProfile{}
	recruitModel := structs.Recruit{}

	// Delete all existing records.
	db.Where("id > 0").Delete(&recruitProfileModel)
	db.Where("id > 0").Delete(&recruitModel)
}

func HandleTeamProfileValues(ts structs.Timestamp) structs.Timestamp {
	db := dbprovider.GetInstance().GetDB()
	collegeTeams := GetAllCollegeTeams()
	collegeStandings := GetAllCollegeStandingsBySeasonID(strconv.Itoa(int(ts.SeasonID)))
	allCollegeStandings := repository.FindAllCollegeStandings(repository.StandingsQuery{})
	collegeStandingsMap := MakeCollegeStandingsMap(collegeStandings)
	coachRecords := MakeCollegeStandingsMapByCoachName(allCollegeStandings)
	allCollegeGames := repository.FindCollegeGames(repository.GamesClauses{SeasonID: strconv.Itoa(int(ts.SeasonID))})
	collegeGamesMap := MakeCollegeGameMapByTeamID(allCollegeGames)

	// Prestige Map Modifier. 1 == Did not make past first round of post season, 2 == frozen four, 3 == national championship
	conferencePrestigeMap := make(map[uint]uint)

	for _, t := range collegeTeams {
		if t.ID > 72 && ts.SeasonID == 1 {
			continue
		}
		if t.ID > 74 && ts.SeasonID == 2 {
			continue
		}

		standings := collegeStandingsMap[t.ID]

		// Program Development Rating
		programDevelopment := t.ProgramPrestige
		totalWins := standings.TotalWins + standings.TotalOTWins
		totalGamesForStandings := standings.TotalWins + standings.TotalLosses + standings.TotalOTWins + standings.TotalOTLosses
		var winPct float64 = float64(totalWins) / float64(totalGamesForStandings)
		programDevelopmentMod := 0
		if winPct < 0.25 {
			programDevelopmentMod += -3
		} else if winPct < 0.5 {
			programDevelopmentMod += -1
		} else if winPct >= 0.75 {
			programDevelopmentMod += 1
		} else if winPct >= 1 {
			programDevelopmentMod += 2
		}

		if strings.Contains(standings.PostSeasonStatus, "Quarterfinals") {
			programDevelopmentMod += 1
		}

		if strings.Contains(standings.PostSeasonStatus, "Frozen Four") || strings.Contains(standings.PostSeasonStatus, "National Champion Runner-Up") {
			programDevelopmentMod += 2
		} else if strings.Contains(standings.PostSeasonStatus, "National Champion") {
			programDevelopmentMod += 3
		}

		programDevelopment += uint8(programDevelopmentMod)
		if programDevelopment < 1 {
			programDevelopment = 1
		} else if programDevelopment > 10 {
			programDevelopment = 10
		}

		// Professional Development Rating
		// Do this when migrating players from draft to API. Skip.

		// Coach Rating
		// This is the historical w/l record of the coach in question.
		coachRating := 0
		coach := t.Coach
		coachRecords := coachRecords[coach]
		coachWins := 0
		coachOTWins := 0
		coachLosses := 0
		coachOTLosses := 0
		for _, cr := range coachRecords {
			coachWins += int(cr.TotalWins)
			coachOTWins += int(cr.TotalOTWins)
			coachLosses += int(cr.TotalLosses)
			coachOTLosses += int(cr.TotalOTLosses)
		}
		totalGames := coachWins + coachOTWins + coachLosses + coachOTLosses
		winPercentage := float64(coachWins+coachOTWins) / float64(totalGames)
		// Normalize within a 1-10 range
		coachRating = int(winPercentage*9) + 1

		// Season Momentum -- Normalize win percentage to 1-10 scale
		seasonMomentum := int(winPct*9) + 1

		// Conference Prestige
		teamGames := collegeGamesMap[t.ID]
		for _, g := range teamGames {
			if !g.IsPlayoffGame {
				continue
			}
			if strings.Contains(g.GameTitle, "Round of 16") {
				// Get Max value
				maxValue := math.Max(float64(conferencePrestigeMap[uint(t.ConferenceID)]), 1)
				conferencePrestigeMap[uint(t.ConferenceID)] = uint(maxValue)
			} else if strings.Contains(g.GameTitle, "Quarterfinal") {
				maxValue := math.Max(float64(conferencePrestigeMap[uint(t.ConferenceID)]), 2)
				conferencePrestigeMap[uint(t.ConferenceID)] = uint(maxValue)
			} else if strings.Contains(g.GameTitle, "Frozen Four") {
				maxValue := math.Max(float64(conferencePrestigeMap[uint(t.ConferenceID)]), 3)
				conferencePrestigeMap[uint(t.ConferenceID)] = uint(maxValue)
			} else if strings.Contains(g.GameTitle, "National Championship") {
				maxValue := math.Max(float64(conferencePrestigeMap[uint(t.ConferenceID)]), 4)
				conferencePrestigeMap[uint(t.ConferenceID)] = uint(maxValue)
			}
		}

		t.UpdateRecordRatings(programDevelopment, uint8(coachRating), uint8(seasonMomentum))

		repository.SaveCollegeTeamRecord(db, t)
	}

	for _, t := range collegeTeams {
		if t.ConferenceID == 7 {
			continue // Independents are not in a conference and thus cannot have prestige impacted.
		}
		conferencePrestigeStatus := conferencePrestigeMap[uint(t.ConferenceID)]
		conferenceMod := 0

		switch conferencePrestigeStatus {
		case 1:
			conferenceMod -= 1
		case 2:
			conferenceMod += 0
		case 3:
			conferenceMod += 1
		case 4:
			conferenceMod += 2
		}

		newConferencePrestige := t.ConferencePrestige + uint8(conferenceMod)
		t.UpdateConferencePrestige(newConferencePrestige)
		repository.SaveCollegeTeamRecord(db, t)
	}

	return ts
}

func HandleRecruitingTeamProfileReset() {
	db := dbprovider.GetInstance().GetDB()

	teamProfiles := repository.FindTeamRecruitingProfiles(false)

	// sort team profiles by composite score
	sort.Slice(teamProfiles, func(i, j int) bool {
		return teamProfiles[i].CompositeScore > teamProfiles[j].CompositeScore
	})

	for idx, tp := range teamProfiles {
		tp.AssignHistoricRank(idx + 1)
		tp.ResetWeeklyPoints(50, true)
		tp.ResetScholarshipCount()
		tp.ResetStarCount()
		tp.ResetScores()
		repository.SaveTeamProfileRecord(db, tp)
	}
}

func HandleTransferPortalTables() {
	db := dbprovider.GetInstance().GetDB()

	// Delete All Records in the Scouting Profile Table
	db.Where("id > 0").Delete(&structs.TransferPortalProfile{})
}

func HandleDraftTables() {
	db := dbprovider.GetInstance().GetDB()

	// Delete All Records in the Scouting Profile Table
	db.Where("id > 0").Delete(&structs.ScoutingProfile{})
	// Reset War Rooms
	db.Model(&structs.ProWarRoom{}).Where("spent_points > 0").Update("spent_points", 0)
}

func GenerateStandingsForNewSeason(ts structs.Timestamp) structs.Timestamp {
	db := dbprovider.GetInstance().GetDB()

	collegeTeams := repository.FindAllCollegeTeams(repository.TeamClauses{})
	proTeams := repository.FindAllProTeams(repository.TeamClauses{})
	collegeStandingsUpsert := []structs.CollegeStandings{}
	proStandingsUpsert := []structs.ProfessionalStandings{}

	for _, team := range collegeTeams {
		standings := structs.CollegeStandings{
			BaseStandings: structs.BaseStandings{
				TeamID:       team.ID,
				TeamName:     team.TeamName,
				Coach:        team.Coach,
				SeasonID:     ts.SeasonID,
				Season:       ts.Season,
				LeagueID:     uint(team.LeagueID),
				ConferenceID: uint(team.ConferenceID),
			},
		}

		collegeStandingsUpsert = append(collegeStandingsUpsert, standings)
	}

	for _, team := range proTeams {
		coach := humanAchievementUsername(team.Coach)
		if coach == "" {
			coach = humanAchievementUsername(team.Owner)
		}
		standings := structs.ProfessionalStandings{
			BaseStandings: structs.BaseStandings{
				TeamID:       team.ID,
				TeamName:     team.TeamName,
				Coach:        coach,
				SeasonID:     ts.SeasonID,
				Season:       ts.Season,
				LeagueID:     uint(team.LeagueID),
				ConferenceID: uint(team.ConferenceID),
			},
			DivisionID: uint(team.DivisionID),
		}

		proStandingsUpsert = append(proStandingsUpsert, standings)
	}

	repository.CreateCollegeStandingsRecordsBatch(db, collegeStandingsUpsert, 50)
	repository.CreateProStandingsRecordsBatch(db, proStandingsUpsert, 50)

	return ts
}
