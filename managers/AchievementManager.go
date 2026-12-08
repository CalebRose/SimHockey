package managers

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"strconv"
	"strings"
	"time"

	util "github.com/CalebRose/SimHockey/_util"
	fb "github.com/CalebRose/SimHockey/firebase"
	"github.com/CalebRose/SimHockey/structs"
	"gorm.io/gorm"
)

type PendingAchievement struct {
	username string
	award    fb.AchievementAward
}

func collegeTeamAchievements(team structs.CollegeTeam, season uint) ([]PendingAchievement, error) {
	add := func(awards *[]PendingAchievement, username string, teamID uint, typeID int64, replacements map[string]string) {
		username = strings.TrimSpace(username)
		if username == "" || strings.EqualFold(username, "ai") {
			return
		}
		*awards = append(*awards, PendingAchievement{
			username: username,
			award: fb.AchievementAward{
				AchievementTypeID: typeID, TeamID: int64(teamID),
				Replacements: replacements,
			},
		})
	}
	var awards []PendingAchievement
	ghostTeamIDs := []uint{4, 31, 65, 66, 67, 68, 69, 70, 71, 72, 73, 74, 120, 121, 122}

	if util.Contains(ghostTeamIDs, team.ID) && team.IsUserCoached {
		add(&awards, team.Coach, team.ID, 109, nil)
	}
	return awards, nil
}

func collegeGameAchievements(game structs.CollegeGame, season uint) ([]PendingAchievement, error) {
	if !game.GameComplete || game.IsPreseason || game.LeagueID != 1 {
		return nil, nil
	}
	if game.HomeTeamWin == game.AwayTeamWin {
		if game.IsNationalChampionship || game.IsConferenceTournament ||
			(game.IsPlayoffGame && strings.Contains(game.GameTitle, "Frozen Four")) {
			return nil, fmt.Errorf("college game %d does not have exactly one winner", game.ID)
		}
		return nil, nil
	}
	add := func(awards *[]PendingAchievement, username string, teamID uint, typeID int64, replacements map[string]string) {
		username = strings.TrimSpace(username)
		if username == "" || strings.EqualFold(username, "ai") {
			return
		}
		*awards = append(*awards, PendingAchievement{
			username: username,
			award: fb.AchievementAward{
				AchievementTypeID: typeID, TeamID: int64(teamID), SeasonID: int64(game.SeasonID),
				Replacements: replacements,
			},
		})
	}
	seasonReplacement := map[string]string{"Season": strconv.FormatUint(uint64(season), 10)}
	var awards []PendingAchievement
	winner, loser, teamID, losingTeamID := game.AwayTeamCoach, game.HomeTeamCoach, game.AwayTeamID, game.HomeTeamID
	winnerScore, loserScore := game.AwayTeamScore, game.HomeTeamScore
	if game.HomeTeamWin {
		winner, loser, teamID, losingTeamID = game.HomeTeamCoach, game.AwayTeamCoach, game.HomeTeamID, game.AwayTeamID
		winnerScore, loserScore = game.HomeTeamScore, game.AwayTeamScore
	}
	if game.IsNationalChampionship {
		add(&awards, winner, teamID, 4, seasonReplacement)
	}
	if game.IsPlayoffGame && strings.Contains(game.GameTitle, "Frozen Four") {
		add(&awards, game.HomeTeamCoach, game.HomeTeamID, 89, seasonReplacement)
		add(&awards, game.AwayTeamCoach, game.AwayTeamID, 89, seasonReplacement)
	}

	if strings.Contains(game.GameTitle, "Toilet") {
		add(&awards, winner, teamID, 71, seasonReplacement)
		add(&awards, loser, losingTeamID, 67, seasonReplacement)
	}

	if game.IsConferenceTournament && strings.HasSuffix(game.GameTitle, " Conference Finals") {
		conference := strings.TrimSpace(strings.TrimSuffix(game.GameTitle, " Conference Finals"))
		if conference == "" {
			return nil, fmt.Errorf("college game %d has no conference name", game.ID)
		}
		add(&awards, winner, teamID, 15, map[string]string{
			"Season": strconv.FormatUint(uint64(season), 10), "Conference": conference,
		})
	}

	// Invitational
	if game.IsInvitational && strings.HasSuffix(game.GameTitle, " - Finals") {
		add(&awards, winner, teamID, 47, seasonReplacement)
	}

	// Blowout Victory
	if winnerScore >= loserScore && winnerScore-loserScore >= 10 {
		add(&awards, winner, teamID, 100, nil)
		add(&awards, loser, losingTeamID, 101, nil)
	}

	// Beat TuscanSota
	if strings.EqualFold(strings.TrimSpace(loser), "TuscanSota") {
		add(&awards, winner, teamID, 112, nil)
	}

	// If Playing at Simon Fraser
	if game.HomeTeamID == 67 {
		add(&awards, game.AwayTeamCoach, game.AwayTeamID, 108, nil) // Assuming 113 is the achievement ID for playing at Simon Fraser
	}
	if losingTeamID == 16 {
		add(&awards, winner, teamID, 125, nil) // Assuming 113 is the achievement ID for playing at Simon Fraser
	}

	for _, pending := range awards {
		if (pending.award.AchievementTypeID == 4 || pending.award.AchievementTypeID == 15 ||
			pending.award.AchievementTypeID == 47 || pending.award.AchievementTypeID == 89) &&
			(season == 0 || game.SeasonID == 0) {
			return nil, fmt.Errorf("college game %d has no season", game.ID)
		}
	}
	return awards, nil
}

func AwardPendingAchievements(ctx context.Context, awards []PendingAchievement, uids map[string]string) error {
	var ready []fb.AchievementAward
	var errs []error
	for _, pending := range awards {
		uid, found := uids[pending.username]
		if !found {
			var err error
			uid, err = fb.ResolveAchievementRecipient(ctx, pending.username)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			uids[pending.username] = uid
		}
		pending.award.UserID = uid
		ready = append(ready, pending.award)
	}
	if err := fb.AwardAchievements(ctx, ready); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

func rewardCollegeGameAchievements(game structs.CollegeGame, season uint) {
	awards, err := collegeGameAchievements(game, season)
	if err == nil && len(awards) > 0 {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		err = AwardPendingAchievements(ctx, awards, make(map[string]string))
		cancel()
	}
	if err != nil {
		log.Printf("achievement: college game %d: %v", game.ID, err)
	}
}

func professionalChampionAchievements(team structs.ProfessionalTeam, seasonID, season uint) []PendingAchievement {
	return professionalStaffAchievements(team, seasonID, 8, map[string]string{"Season": strconv.FormatUint(uint64(season), 10)})
}

func professionalStaffAchievements(team structs.ProfessionalTeam, seasonID uint, typeID int64, replacements map[string]string) []PendingAchievement {
	seen := make(map[string]bool)
	var awards []PendingAchievement
	for _, username := range []string{team.Owner, team.GM, team.Scout, team.Coach, team.Marketing} {
		username = strings.TrimSpace(username)
		if username == "" || strings.EqualFold(username, "ai") || seen[username] {
			continue
		}
		seen[username] = true
		awards = append(awards, PendingAchievement{
			username: username,
			award: fb.AchievementAward{
				AchievementTypeID: typeID, TeamID: int64(team.ID), SeasonID: int64(seasonID),
				Replacements: replacements,
			},
		})
	}
	return awards
}

func expensiveContractAchievements(team structs.ProfessionalTeam, seasonID uint, length int, salaries [5]float32) ([]PendingAchievement, error) {
	if length < 1 || length > len(salaries) {
		return nil, fmt.Errorf("invalid contract length %d for team %d", length, team.ID)
	}
	var total float64
	for _, salary := range salaries[:length] {
		if math.IsNaN(float64(salary)) || math.IsInf(float64(salary), 0) || salary < 0 {
			return nil, fmt.Errorf("invalid salary for team %d", team.ID)
		}
		total += float64(salary)
	}
	if total/float64(length) <= 12 {
		return nil, nil
	}
	return professionalStaffAchievements(team, seasonID, 120, nil), nil
}

func rewardExpensiveContract(team structs.ProfessionalTeam, seasonID uint, length int, salaries [5]float32) {
	awards, err := expensiveContractAchievements(team, seasonID, length, salaries)
	if err == nil && len(awards) > 0 {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		err = AwardPendingAchievements(ctx, awards, make(map[string]string))
		cancel()
	}
	if err != nil {
		log.Printf("achievement: expensive contract team %d: %v", team.ID, err)
	}
}

func rewardProfessionalChampionship(team structs.ProfessionalTeam, seasonID, season uint) {
	awards := professionalChampionAchievements(team, seasonID, season)
	if len(awards) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := AwardPendingAchievements(ctx, awards, make(map[string]string)); err != nil {
		log.Printf("achievement: professional champion team %d: %v", team.ID, err)
	}
}

// BackfillCollegeTournamentChampions marks winners of completed conference finals.
// It only adds missing flags; it does not clear or infer existing champion records.
func BackfillCollegeTournamentChampions(db *gorm.DB, games []structs.CollegeGame) error {
	for _, game := range games {
		if !game.GameComplete || game.IsPreseason || game.LeagueID != 1 ||
			!game.IsConferenceTournament || !strings.HasSuffix(game.GameTitle, " Conference Finals") {
			continue
		}
		if game.HomeTeamWin == game.AwayTeamWin {
			return fmt.Errorf("college game %d does not have exactly one winner", game.ID)
		}
		teamID := game.AwayTeamID
		if game.HomeTeamWin {
			teamID = game.HomeTeamID
		}
		var standings []structs.CollegeStandings
		if err := db.Where("season_id = ? AND team_id = ? AND league_id = ?", game.SeasonID, teamID, 1).
			Find(&standings).Error; err != nil {
			return fmt.Errorf("find conference tournament winner for game %d: %w", game.ID, err)
		}
		if len(standings) != 1 {
			return fmt.Errorf("expected one standings record for conference tournament winner in game %d, got %d", game.ID, len(standings))
		}
		if !standings[0].IsConferenceTournamentChampion {
			if err := db.Model(&standings[0]).Update("is_conference_tournament_champion", true).Error; err != nil {
				return fmt.Errorf("mark conference tournament winner for game %d: %w", game.ID, err)
			}
		}
	}
	return nil
}
