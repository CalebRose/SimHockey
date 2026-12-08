package managers

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/CalebRose/SimHockey/dbprovider"
	fb "github.com/CalebRose/SimHockey/firebase"
	"github.com/CalebRose/SimHockey/structs"
	"gorm.io/gorm"
)

type postseasonTeamSeason struct {
	season, team uint
}

func humanAchievementUsername(username string) string {
	username = strings.TrimSpace(username)
	if strings.EqualFold(username, "ai") {
		return ""
	}
	return username
}

func topRecruitingClassAchievements(profiles []structs.RecruitingTeamProfile, seasonID, season uint) []PendingAchievement {
	profiles = append([]structs.RecruitingTeamProfile(nil), profiles...)
	sort.Slice(profiles, func(i, j int) bool {
		return profiles[i].CompositeScore > profiles[j].CompositeScore
	})
	var awards []PendingAchievement
	for i, profile := range profiles {
		if i >= 20 {
			break
		}
		username := humanAchievementUsername(profile.Recruiter)
		if !profile.IsUserTeam || username == "" || profile.TeamID == 0 {
			continue
		}
		awards = append(awards, PendingAchievement{username: username, award: fb.AchievementAward{
			AchievementTypeID: 39, TeamID: int64(profile.TeamID), SeasonID: int64(seasonID),
			Replacements: map[string]string{"Season": strconv.FormatUint(uint64(season), 10)},
		}})
	}
	return awards
}

func eliteRosterAchievements(teams []structs.ProfessionalTeam, players []structs.ProfessionalPlayer, seasonID uint) []PendingAchievement {
	elite := make(map[uint]bool)
	for _, player := range players {
		if player.TeamID != 0 && player.Overall >= 45 && !player.IsAffiliatePlayer && !player.IsFreeAgent && !player.IsWaived {
			elite[uint(player.TeamID)] = true
		}
	}
	var awards []PendingAchievement
	for _, team := range teams {
		if team.LeagueID == 1 && elite[team.ID] {
			awards = append(awards, professionalStaffAchievements(team, seasonID, 32, nil)...)
		}
	}
	return awards
}

func professionalJourneymanAchievements(standings []structs.ProfessionalStandings, teams []structs.ProfessionalTeam) []PendingAchievement {
	records := append([]structs.ProfessionalStandings(nil), standings...)
	phlTeams := make(map[uint]bool)
	for _, team := range teams {
		if team.LeagueID == 1 {
			phlTeams[team.ID] = true
		}
	}
	sort.Slice(records, func(i, j int) bool {
		if records[i].SeasonID != records[j].SeasonID {
			return records[i].SeasonID < records[j].SeasonID
		}
		return records[i].TeamID < records[j].TeamID
	})
	teamsByCoach := make(map[string]map[uint]bool)
	var awards []PendingAchievement
	for _, record := range records {
		username := humanAchievementUsername(record.Coach)
		if record.LeagueID != 1 || !phlTeams[record.TeamID] || record.SeasonID == 0 || username == "" {
			continue
		}
		if teamsByCoach[username] == nil {
			teamsByCoach[username] = make(map[uint]bool)
		}
		teams := teamsByCoach[username]
		if teams[record.TeamID] {
			continue
		}
		teams[record.TeamID] = true
		if len(teams) == 5 {
			awards = append(awards, PendingAchievement{username: username, award: fb.AchievementAward{
				AchievementTypeID: 53, TeamID: int64(record.TeamID), SeasonID: int64(record.SeasonID),
			}})
		}
	}
	return awards
}

func hasSeasonResults(s structs.BaseStandings) bool {
	return s.TotalWins > 0 || s.TotalLosses > 0 || s.TotalOTWins > 0 || s.TotalOTLosses > 0
}

// Missing standings or an incomplete postseason field are not evidence of missed playoffs.
func missedThreePostseasons(teamID, seasonID uint, standings map[postseasonTeamSeason]structs.BaseStandings,
	qualified map[postseasonTeamSeason]bool, completeField map[uint]bool) bool {
	if seasonID <= 3 {
		return false
	}
	for prior := seasonID - 3; prior < seasonID; prior++ {
		key := postseasonTeamSeason{prior, teamID}
		s, found := standings[key]
		if !found || !hasSeasonResults(s) || !completeField[prior] || qualified[key] {
			return false
		}
	}
	return true
}

func collegeRebuilderAchievements(standings []structs.CollegeStandings, games []structs.CollegeGame, seasonID uint) []PendingAchievement {
	records := make(map[postseasonTeamSeason]structs.BaseStandings)
	for _, s := range standings {
		if s.LeagueID == 1 && s.SeasonID != 0 && s.TeamID != 0 {
			records[postseasonTeamSeason{s.SeasonID, s.TeamID}] = s.BaseStandings
		}
	}
	games = append([]structs.CollegeGame(nil), games...)
	sort.Slice(games, func(i, j int) bool {
		if games[i].WeekID != games[j].WeekID {
			return games[i].WeekID < games[j].WeekID
		}
		return games[i].ID < games[j].ID
	})
	qualified := make(map[postseasonTeamSeason]bool)
	coaches := make(map[postseasonTeamSeason]string)
	completedParticipants := make(map[uint]map[uint]bool)
	for _, game := range games {
		title := strings.ToLower(game.GameTitle)
		if !game.IsPlayoffGame || game.IsPreseason || game.IsConferenceTournament || game.IsInvitational ||
			strings.Contains(title, "toilet") || (game.LeagueID != 0 && game.LeagueID != 1) ||
			(!strings.Contains(title, "round of 16") && !strings.Contains(title, "quarterfinal") &&
				!strings.Contains(title, "frozen four") && !strings.Contains(title, "national championship") && !game.IsNationalChampionship) {
			continue
		}
		home := postseasonTeamSeason{game.SeasonID, game.HomeTeamID}
		away := postseasonTeamSeason{game.SeasonID, game.AwayTeamID}
		if game.HomeTeamID == 0 || game.AwayTeamID == 0 || game.HomeTeamID == game.AwayTeamID {
			continue
		}
		if _, ok := records[home]; !ok {
			continue
		}
		if _, ok := records[away]; !ok {
			continue
		}
		for _, participant := range []struct {
			key   postseasonTeamSeason
			coach string
		}{{home, game.HomeTeamCoach}, {away, game.AwayTeamCoach}} {
			if !qualified[participant.key] {
				coaches[participant.key] = participant.coach
			}
			qualified[participant.key] = true
			if game.GameComplete {
				if completedParticipants[game.SeasonID] == nil {
					completedParticipants[game.SeasonID] = make(map[uint]bool)
				}
				completedParticipants[game.SeasonID][participant.key.team] = true
			}
		}
	}
	completeField := make(map[uint]bool)
	for season, teams := range completedParticipants {
		completeField[season] = len(teams) >= 16
	}
	var awards []PendingAchievement
	for key := range qualified {
		if key.season != seasonID || !missedThreePostseasons(key.team, seasonID, records, qualified, completeField) {
			continue
		}
		username := coaches[key]
		if strings.TrimSpace(username) == "" {
			username = records[key].Coach
		}
		username = humanAchievementUsername(username)
		if username != "" {
			awards = append(awards, PendingAchievement{username: username, award: fb.AchievementAward{
				AchievementTypeID: 58, TeamID: int64(key.team), SeasonID: int64(seasonID),
			}})
		}
	}
	return awards
}

func professionalRebuilderAchievements(standings []structs.ProfessionalStandings, series []structs.ProSeries, teams []structs.ProfessionalTeam, seasonID uint) []PendingAchievement {
	records := make(map[postseasonTeamSeason]structs.BaseStandings)
	phlTeams := make(map[uint]bool)
	for _, team := range teams {
		if team.LeagueID == 1 {
			phlTeams[team.ID] = true
		}
	}
	for _, s := range standings {
		if s.LeagueID == 1 && s.SeasonID != 0 && phlTeams[s.TeamID] {
			records[postseasonTeamSeason{s.SeasonID, s.TeamID}] = s.BaseStandings
		}
	}
	qualified := make(map[postseasonTeamSeason]bool)
	completedParticipants := make(map[uint]map[uint]bool)
	for _, matchup := range series {
		if !matchup.IsPlayoffGame || matchup.IsInternational || matchup.HomeTeamID == 0 ||
			matchup.AwayTeamID == 0 || matchup.HomeTeamID == matchup.AwayTeamID {
			continue
		}
		home := postseasonTeamSeason{matchup.SeasonID, matchup.HomeTeamID}
		away := postseasonTeamSeason{matchup.SeasonID, matchup.AwayTeamID}
		if _, ok := records[home]; !ok {
			continue
		}
		if _, ok := records[away]; !ok {
			continue
		}
		for _, key := range []postseasonTeamSeason{home, away} {
			qualified[key] = true
			if matchup.SeriesComplete {
				if completedParticipants[key.season] == nil {
					completedParticipants[key.season] = make(map[uint]bool)
				}
				completedParticipants[key.season][key.team] = true
			}
		}
	}
	completeField := make(map[uint]bool)
	for season, participants := range completedParticipants {
		completeField[season] = len(participants) >= 8
	}
	var awards []PendingAchievement
	for _, team := range teams {
		key := postseasonTeamSeason{seasonID, team.ID}
		if team.LeagueID == 1 && qualified[key] &&
			missedThreePostseasons(team.ID, seasonID, records, qualified, completeField) {
			awards = append(awards, professionalStaffAchievements(team, seasonID, 59, nil)...)
		}
	}
	return awards
}

// HandlePostSeasonAchievements runs before recruiting scores are reset. Failures are
// returned for logging; migration deliberately continues even if awards fail.
func HandlePostSeasonAchievements(ts structs.Timestamp) error {
	if ts.SeasonID == 0 || ts.Season == 0 {
		return fmt.Errorf("missing postseason season ID or year")
	}
	db := dbprovider.GetInstance().GetDB()
	uids := make(map[string]string)
	var errs []error
	award := func(label string, awards []PendingAchievement, err error) {
		if err == nil && len(awards) > 0 {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			err = AwardPendingAchievements(ctx, awards, uids)
			cancel()
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", label, err))
		}
	}
	var profiles []structs.RecruitingTeamProfile
	err := db.Find(&profiles).Error
	award("top recruiting classes", topRecruitingClassAchievements(profiles, ts.SeasonID, ts.Season), err)

	var teams []structs.ProfessionalTeam
	teamErr := db.Where("league_id = ?", 1).Find(&teams).Error
	var players []structs.ProfessionalPlayer
	playerErr := db.Where("overall >= ?", 45).Find(&players).Error
	award("elite professional rosters", eliteRosterAchievements(teams, players, ts.SeasonID), errors.Join(teamErr, playerErr))

	var proStandings []structs.ProfessionalStandings
	proErr := db.Where("season_id <= ? AND league_id = ?", ts.SeasonID, 1).Find(&proStandings).Error
	award("professional journeyman", professionalJourneymanAchievements(proStandings, teams), errors.Join(proErr, teamErr))

	if ts.SeasonID > 3 {
		first := ts.SeasonID - 3
		var collegeStandings []structs.CollegeStandings
		collegeErr := db.Where("season_id BETWEEN ? AND ? AND league_id = ?", first, ts.SeasonID, 1).Find(&collegeStandings).Error
		var games []structs.CollegeGame
		gameErr := db.Where("season_id BETWEEN ? AND ? AND is_playoff_game = ?", first, ts.SeasonID, true).Find(&games).Error
		award("college rebuilder", collegeRebuilderAchievements(collegeStandings, games, ts.SeasonID), errors.Join(collegeErr, gameErr))

		var series []structs.ProSeries
		seriesErr := db.Where("season_id BETWEEN ? AND ? AND is_playoff_game = ?", first, ts.SeasonID, true).Find(&series).Error
		award("professional rebuilder", professionalRebuilderAchievements(proStandings, series, teams, ts.SeasonID), errors.Join(proErr, teamErr, seriesErr))
	}
	return errors.Join(errs...)
}

func awardHistoricalProfessionalJourneyman(db *gorm.DB, throughSeasonID uint) error {
	var standings []structs.ProfessionalStandings
	if err := db.Where("season_id <= ? AND league_id = ?", throughSeasonID, 1).Find(&standings).Error; err != nil {
		return fmt.Errorf("load historical professional standings: %w", err)
	}
	var teams []structs.ProfessionalTeam
	if err := db.Where("league_id = ?", 1).Find(&teams).Error; err != nil {
		return fmt.Errorf("load professional teams: %w", err)
	}
	awards := professionalJourneymanAchievements(standings, teams)
	if len(awards) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return AwardPendingAchievements(ctx, awards, make(map[string]string))
}

func awardHistoricalCollegeRebuilders(standings []structs.CollegeStandings, games []structs.CollegeGame) error {
	seasons := make(map[uint]bool)
	for _, s := range standings {
		if s.LeagueID == 1 && s.SeasonID > 3 {
			seasons[s.SeasonID] = true
		}
	}
	var seasonIDs []uint
	for seasonID := range seasons {
		seasonIDs = append(seasonIDs, seasonID)
	}
	sort.Slice(seasonIDs, func(i, j int) bool { return seasonIDs[i] < seasonIDs[j] })
	var awards []PendingAchievement
	for _, seasonID := range seasonIDs {
		awards = append(awards, collegeRebuilderAchievements(standings, games, seasonID)...)
	}
	if len(awards) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return AwardPendingAchievements(ctx, awards, make(map[string]string))
}
