package managers

import (
	"testing"

	"github.com/CalebRose/SimHockey/structs"
)

func TestJourneymanAchievements(t *testing.T) {
	var standings []structs.CollegeStandings
	add := func(team, season, league uint, coach string) {
		standings = append(standings, structs.CollegeStandings{BaseStandings: structs.BaseStandings{
			TeamID: team, SeasonID: season, LeagueID: league, Coach: coach,
		}})
	}
	for i := uint(1); i <= 4; i++ {
		add(i, i, 1, "coach")
	}
	add(1, 5, 1, "coach")
	add(5, 5, 2, "coach")
	add(6, 6, 1, "AI")
	if got := journeymanAchievements(standings); len(got) != 0 {
		t.Fatalf("duplicate teams and other leagues must not qualify: %+v", got)
	}
	add(5, 6, 1, "coach")
	add(6, 7, 1, "coach")
	got := journeymanAchievements(standings)
	if len(got) != 1 || got[0].username != "coach" || got[0].award.AchievementTypeID != 52 ||
		got[0].award.TeamID != 5 || got[0].award.SeasonID != 6 {
		t.Fatalf("unexpected awards: %+v", got)
	}
}

func TestNoPlaceLikeHomeAchievements(t *testing.T) {
	standings := []structs.CollegeStandings{{BaseStandings: structs.BaseStandings{TeamID: 1, SeasonID: 2, LeagueID: 1}}}
	home := structs.CollegeGame{BaseGame: structs.BaseGame{
		SeasonID: 2, HomeTeamID: 1, AwayTeamID: 2, HomeTeamCoach: "coach", HomeTeamWin: true, GameComplete: true,
	}}
	away := structs.CollegeGame{BaseGame: structs.BaseGame{
		SeasonID: 2, HomeTeamID: 3, AwayTeamID: 1, AwayTeamCoach: "coach", HomeTeamWin: true, GameComplete: true,
	}}
	t.Run("qualifies and ignores neutral and postseason", func(t *testing.T) {
		neutral, playoff := away, away
		neutral.IsNeutralSite = true
		neutral.GameComplete = false
		playoff.IsPlayoffGame = true
		playoff.HomeTeamWin, playoff.AwayTeamWin = false, true
		got := noPlaceLikeHomeAchievements(standings, []structs.CollegeGame{home, away, neutral, playoff})
		if len(got) != 1 || got[0].username != "coach" || got[0].award.AchievementTypeID != 62 {
			t.Fatalf("unexpected award: %+v", got)
		}
	})
	for _, tc := range []struct {
		name string
		edit func(*structs.CollegeGame)
	}{
		{"road win", func(g *structs.CollegeGame) { g.HomeTeamWin = false; g.AwayTeamWin = true }},
		{"overtime road win", func(g *structs.CollegeGame) { g.HomeTeamWin = false; g.AwayTeamWin = true; g.IsOvertime = true }},
		{"unfinished", func(g *structs.CollegeGame) { g.GameComplete = false }},
		{"coach changed", func(g *structs.CollegeGame) { g.AwayTeamCoach = "another" }},
		{"AI coach", func(g *structs.CollegeGame) { g.AwayTeamCoach = "ai" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			modified := away
			tc.edit(&modified)
			if got := noPlaceLikeHomeAchievements(standings, []structs.CollegeGame{home, modified}); len(got) != 0 {
				t.Fatalf("unexpected awards: %+v", got)
			}
		})
	}
	lostHome := home
	lostHome.HomeTeamWin, lostHome.AwayTeamWin = false, true
	lostHome.IsOvertime = true
	if got := noPlaceLikeHomeAchievements(standings, []structs.CollegeGame{lostHome, away}); len(got) != 0 {
		t.Fatalf("home overtime loss should not qualify: %+v", got)
	}
	if got := noPlaceLikeHomeAchievements(standings, []structs.CollegeGame{home}); len(got) != 0 {
		t.Fatalf("missing road games should not qualify: %+v", got)
	}
}
