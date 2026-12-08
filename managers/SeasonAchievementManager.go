package managers

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	fb "github.com/CalebRose/SimHockey/firebase"
	"github.com/CalebRose/SimHockey/structs"
	"gorm.io/gorm"
)

func journeymanAchievements(standings []structs.CollegeStandings) []PendingAchievement {
	records := append([]structs.CollegeStandings(nil), standings...)
	sort.Slice(records, func(i, j int) bool {
		if records[i].SeasonID != records[j].SeasonID {
			return records[i].SeasonID < records[j].SeasonID
		}
		return records[i].TeamID < records[j].TeamID
	})
	teamsByCoach := make(map[string]map[uint]bool)
	awarded := make(map[string]bool)
	var awards []PendingAchievement
	for _, record := range records {
		username := strings.TrimSpace(record.Coach)
		if record.LeagueID != 1 || record.TeamID == 0 || record.SeasonID == 0 ||
			username == "" || strings.EqualFold(username, "ai") {
			continue
		}
		teams := teamsByCoach[username]
		if teams == nil {
			teams = make(map[uint]bool)
			teamsByCoach[username] = teams
		}
		teams[record.TeamID] = true
		if len(teams) >= 5 && !awarded[username] {
			awards = append(awards, PendingAchievement{username: username, award: fb.AchievementAward{
				AchievementTypeID: 52, TeamID: int64(record.TeamID), SeasonID: int64(record.SeasonID),
			}})
			awarded[username] = true
		}
	}
	return awards
}

func noPlaceLikeHomeAchievements(standings []structs.CollegeStandings, games []structs.CollegeGame) []PendingAchievement {
	type seasonTeam struct{ season, team uint }
	type record struct {
		home, away int
		coach      string
		invalid    bool
	}
	records := make(map[seasonTeam]*record)
	for _, s := range standings {
		if s.LeagueID == 1 && s.TeamID != 0 && s.SeasonID != 0 {
			records[seasonTeam{s.SeasonID, s.TeamID}] = &record{}
		}
	}
	for _, game := range games {
		if game.IsPreseason || game.IsPlayoffGame || game.IsConferenceTournament || game.IsNationalChampionship || game.IsNeutralSite {
			continue
		}
		for _, home := range []bool{true, false} {
			teamID, username := game.AwayTeamID, game.AwayTeamCoach
			win := game.AwayTeamWin
			if home {
				teamID, username, win = game.HomeTeamID, game.HomeTeamCoach, game.HomeTeamWin
			}
			r := records[seasonTeam{game.SeasonID, teamID}]
			if r == nil {
				continue
			}
			username = strings.TrimSpace(username)
			if !game.GameComplete || game.HomeTeamWin == game.AwayTeamWin ||
				username == "" || strings.EqualFold(username, "ai") ||
				(r.coach != "" && r.coach != username) {
				r.invalid = true
			}
			if r.coach == "" {
				r.coach = username
			}
			if home {
				r.home++
				if !win {
					r.invalid = true
				}
			} else {
				r.away++
				if win {
					r.invalid = true
				}
			}
		}
	}
	var awards []PendingAchievement
	for key, r := range records {
		if !r.invalid && r.home > 0 && r.away > 0 {
			awards = append(awards, PendingAchievement{username: r.coach, award: fb.AchievementAward{
				AchievementTypeID: 62, TeamID: int64(key.team), SeasonID: int64(key.season),
			}})
		}
	}
	sort.Slice(awards, func(i, j int) bool {
		if awards[i].award.SeasonID != awards[j].award.SeasonID {
			return awards[i].award.SeasonID < awards[j].award.SeasonID
		}
		return awards[i].award.TeamID < awards[j].award.TeamID
	})
	return awards
}

// awardCompletedCollegeSeasonAchievements evaluates completed regular seasons.
func awardCompletedCollegeSeasonAchievements(db *gorm.DB, throughSeasonID uint) error {
	var standings []structs.CollegeStandings
	if err := db.Where("season_id <= ? AND league_id = ?", throughSeasonID, 1).Find(&standings).Error; err != nil {
		return fmt.Errorf("load completed college standings: %w", err)
	}
	var games []structs.CollegeGame
	if err := db.Where("season_id <= ? AND is_preseason = ? AND is_playoff_game = ? AND is_conference_tournament = ?",
		throughSeasonID, false, false, false).Find(&games).Error; err != nil {
		return fmt.Errorf("load college regular-season games: %w", err)
	}
	awards := append(journeymanAchievements(standings), noPlaceLikeHomeAchievements(standings, games)...)
	if len(awards) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return AwardPendingAchievements(ctx, awards, make(map[string]string))
}
