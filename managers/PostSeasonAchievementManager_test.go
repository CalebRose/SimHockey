package managers

import (
	"fmt"
	"testing"

	"github.com/CalebRose/SimHockey/structs"
	"gorm.io/gorm"
)

func TestTopRecruitingClassAchievements(t *testing.T) {
	var profiles []structs.RecruitingTeamProfile
	for i := 1; i <= 21; i++ {
		profiles = append(profiles, structs.RecruitingTeamProfile{
			TeamID: uint(i), CompositeScore: float32(22 - i), IsUserTeam: true, Recruiter: fmt.Sprintf("coach%d", i),
		})
	}
	profiles[0].IsUserTeam = false
	profiles[1].Recruiter = " AI "
	awards := topRecruitingClassAchievements(profiles, 4, 2025)
	if len(awards) != 18 {
		t.Fatalf("expected 18 human awards from the top 20, got %d", len(awards))
	}
	if last := awards[len(awards)-1]; last.username != "coach20" || last.award.AchievementTypeID != 39 ||
		last.award.SeasonID != 4 || last.award.Replacements["Season"] != "2025" {
		t.Fatalf("unexpected last award: %+v", last)
	}
}

func TestEliteRosterAchievements(t *testing.T) {
	team := structs.ProfessionalTeam{
		Model: gorm.Model{ID: 1}, BaseTeam: structs.BaseTeam{LeagueID: 1, Coach: "AI"},
		Owner: "owner", GM: "owner", Scout: "scout",
	}
	player := structs.ProfessionalPlayer{BasePlayer: structs.BasePlayer{TeamID: 1, Overall: 44}}
	if got := eliteRosterAchievements([]structs.ProfessionalTeam{team}, []structs.ProfessionalPlayer{player}, 4); len(got) != 0 {
		t.Fatalf("44 overall should not qualify: %+v", got)
	}
	player.Overall = 45
	if got := eliteRosterAchievements([]structs.ProfessionalTeam{team}, []structs.ProfessionalPlayer{player, player}, 4); len(got) != 2 ||
		got[0].username != "owner" || got[1].username != "scout" || got[0].award.AchievementTypeID != 32 {
		t.Fatalf("expected unique human staff awards: %+v", got)
	}
	for _, change := range []func(*structs.ProfessionalPlayer){
		func(p *structs.ProfessionalPlayer) { p.IsAffiliatePlayer = true },
		func(p *structs.ProfessionalPlayer) { p.IsFreeAgent = true },
		func(p *structs.ProfessionalPlayer) { p.IsWaived = true },
	} {
		inactive := player
		change(&inactive)
		if got := eliteRosterAchievements([]structs.ProfessionalTeam{team}, []structs.ProfessionalPlayer{inactive}, 4); len(got) != 0 {
			t.Fatalf("inactive player should not qualify: %+v", got)
		}
	}
}

func TestProfessionalJourneymanAchievements(t *testing.T) {
	var standings []structs.ProfessionalStandings
	var teams []structs.ProfessionalTeam
	for i := uint(1); i <= 5; i++ {
		teams = append(teams, structs.ProfessionalTeam{Model: gorm.Model{ID: i}, BaseTeam: structs.BaseTeam{LeagueID: 1}})
	}
	for i := uint(1); i <= 4; i++ {
		standings = append(standings, structs.ProfessionalStandings{BaseStandings: structs.BaseStandings{
			SeasonID: i, TeamID: i, LeagueID: 1, Coach: "owner",
		}})
	}
	standings = append(standings,
		structs.ProfessionalStandings{BaseStandings: structs.BaseStandings{SeasonID: 5, TeamID: 1, LeagueID: 1, Coach: "owner"}},
		structs.ProfessionalStandings{BaseStandings: structs.BaseStandings{SeasonID: 5, TeamID: 5, LeagueID: 2, Coach: "owner"}},
		structs.ProfessionalStandings{BaseStandings: structs.BaseStandings{SeasonID: 5, TeamID: 6, LeagueID: 1, Coach: "AI"}})
	if got := professionalJourneymanAchievements(standings, teams); len(got) != 0 {
		t.Fatalf("duplicates, other leagues and AI must not qualify: %+v", got)
	}
	standings = append(standings, structs.ProfessionalStandings{BaseStandings: structs.BaseStandings{
		SeasonID: 6, TeamID: 5, LeagueID: 1, Coach: "owner",
	}})
	got := professionalJourneymanAchievements(standings, teams)
	if len(got) != 1 || got[0].username != "owner" || got[0].award.TeamID != 5 || got[0].award.AchievementTypeID != 53 {
		t.Fatalf("unexpected journeyman awards: %+v", got)
	}
	teams[4].LeagueID = 2
	if got := professionalJourneymanAchievements(standings, teams); len(got) != 0 {
		t.Fatalf("foreign team with incorrectly labeled standings should not qualify: %+v", got)
	}
}

func collegeRebuilderFixture() ([]structs.CollegeStandings, []structs.CollegeGame) {
	var standings []structs.CollegeStandings
	var games []structs.CollegeGame
	for season := uint(1); season <= 4; season++ {
		for team := uint(1); team <= 17; team++ {
			standings = append(standings, structs.CollegeStandings{BaseStandings: structs.BaseStandings{
				SeasonID: season, TeamID: team, LeagueID: 1, Coach: "standings coach", TotalWins: 1,
			}})
		}
		for n := uint(0); n < 8; n++ {
			home, away := 2+2*n, 3+2*n
			if season == 4 && n == 0 {
				home = 1
			}
			games = append(games, structs.CollegeGame{Model: gorm.Model{ID: uint(len(games) + 1)}, BaseGame: structs.BaseGame{
				SeasonID: season, HomeTeamID: home, AwayTeamID: away, IsPlayoffGame: true,
				GameComplete: true, GameTitle: "SimCHL Round of 16", LeagueID: 1,
			}})
		}
	}
	return standings, games
}

func TestCollegeRebuilderAchievements(t *testing.T) {
	standings, games := collegeRebuilderFixture()
	awards := collegeRebuilderAchievements(standings, games, 4)
	if len(awards) != 1 || awards[0].username != "standings coach" || awards[0].award.TeamID != 1 ||
		awards[0].award.AchievementTypeID != 58 {
		t.Fatalf("expected standings coach to receive rebuilder: %+v", awards)
	}
	games[24].HomeTeamCoach = "event coach"
	if got := collegeRebuilderAchievements(standings, games, 4); len(got) != 1 || got[0].username != "event coach" {
		t.Fatalf("expected event coach to take precedence: %+v", got)
	}
	games[24].HomeTeamCoach = "AI"
	if got := collegeRebuilderAchievements(standings, games, 4); len(got) != 0 {
		t.Fatalf("AI event coach must not fall back to standings: %+v", got)
	}
	games[24].HomeTeamCoach = ""
	missing := append([]structs.CollegeStandings(nil), standings[1:]...)
	if got := collegeRebuilderAchievements(missing, games, 4); len(got) != 0 {
		t.Fatalf("missing prior standings should not qualify: %+v", got)
	}
	noResults := append([]structs.CollegeStandings(nil), standings...)
	noResults[0].TotalWins = 0
	if got := collegeRebuilderAchievements(noResults, games, 4); len(got) != 0 {
		t.Fatalf("prior standings without results should not qualify: %+v", got)
	}
	if got := collegeRebuilderAchievements(standings, games[1:], 4); len(got) != 0 {
		t.Fatalf("incomplete prior playoff field should not qualify: %+v", got)
	}
	prior := games[0]
	prior.HomeTeamID = 1
	if got := collegeRebuilderAchievements(standings, append(games, prior), 4); len(got) != 0 {
		t.Fatalf("prior playoff appearance should disqualify: %+v", got)
	}
	for _, edit := range []func(*structs.CollegeGame){
		func(g *structs.CollegeGame) { g.IsConferenceTournament = true },
		func(g *structs.CollegeGame) { g.IsInvitational = true },
		func(g *structs.CollegeGame) { g.IsPreseason = true },
		func(g *structs.CollegeGame) { g.GameTitle = "SimCHL Toilet Bowl" },
	} {
		exhibition := games[24]
		edit(&exhibition)
		if got := collegeRebuilderAchievements(standings, append(games[:24:24], exhibition), 4); len(got) != 0 {
			t.Fatalf("non-national postseason game should not qualify: %+v", got)
		}
	}
}

func professionalRebuilderFixture() ([]structs.ProfessionalStandings, []structs.ProSeries, []structs.ProfessionalTeam) {
	var standings []structs.ProfessionalStandings
	var series []structs.ProSeries
	for season := uint(1); season <= 4; season++ {
		for team := uint(1); team <= 9; team++ {
			standings = append(standings, structs.ProfessionalStandings{BaseStandings: structs.BaseStandings{
				SeasonID: season, TeamID: team, LeagueID: 1, TotalWins: 1,
			}})
		}
		for n := uint(0); n < 4; n++ {
			home, away := 2+2*n, 3+2*n
			if season == 4 && n == 0 {
				home = 1
			}
			series = append(series, structs.ProSeries{BaseSeries: structs.BaseSeries{
				SeasonID: season, HomeTeamID: home, AwayTeamID: away, IsPlayoffGame: true, SeriesComplete: true,
			}})
		}
	}
	teams := []structs.ProfessionalTeam{{Model: gorm.Model{ID: 1}, BaseTeam: structs.BaseTeam{LeagueID: 1, Coach: "AI"},
		Owner: "owner", GM: "owner", Scout: "scout"}}
	for i := uint(2); i <= 9; i++ {
		teams = append(teams, structs.ProfessionalTeam{Model: gorm.Model{ID: i}, BaseTeam: structs.BaseTeam{LeagueID: 1}})
	}
	return standings, series, teams
}

func TestProfessionalRebuilderAchievements(t *testing.T) {
	standings, series, teams := professionalRebuilderFixture()
	got := professionalRebuilderAchievements(standings, series, teams, 4)
	if len(got) != 2 || got[0].username != "owner" || got[1].username != "scout" || got[0].award.AchievementTypeID != 59 {
		t.Fatalf("expected unique current staff awards: %+v", got)
	}
	if got := professionalRebuilderAchievements(standings[1:], series, teams, 4); len(got) != 0 {
		t.Fatalf("missing prior standings should not qualify: %+v", got)
	}
	if got := professionalRebuilderAchievements(standings, series[1:], teams, 4); len(got) != 0 {
		t.Fatalf("incomplete prior playoff field should not qualify: %+v", got)
	}
	incomplete := append([]structs.ProSeries(nil), series...)
	incomplete[0].SeriesComplete = false
	if got := professionalRebuilderAchievements(standings, incomplete, teams, 4); len(got) != 0 {
		t.Fatalf("unfinished prior playoff series should not establish a complete field: %+v", got)
	}
	prior := series[0]
	prior.HomeTeamID = 1
	if got := professionalRebuilderAchievements(standings, append(series, prior), teams, 4); len(got) != 0 {
		t.Fatalf("prior playoff appearance should disqualify: %+v", got)
	}
	series[12].IsInternational = true
	if got := professionalRebuilderAchievements(standings, series, teams, 4); len(got) != 0 {
		t.Fatalf("international playoff must not qualify: %+v", got)
	}
}
