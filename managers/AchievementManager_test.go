package managers

import (
	"testing"

	"github.com/CalebRose/SimHockey/structs"
	"gorm.io/gorm"
)

func TestCollegePollAchievements(t *testing.T) {
	poll := structs.CollegePollOfficial{SeasonID: 4, Rank1ID: 10, Rank2ID: 20}
	team := structs.CollegeTeam{
		Model: gorm.Model{ID: 10}, BaseTeam: structs.BaseTeam{Coach: " coach ", LeagueID: 1}, IsUserCoached: true,
	}
	teams := map[uint]structs.CollegeTeam{
		10: team,
		20: {Model: gorm.Model{ID: 20}, BaseTeam: structs.BaseTeam{Coach: "runner-up", LeagueID: 1}, IsUserCoached: true},
	}
	awards := collegePollAchievements(poll, teams)
	if len(awards) != 1 || awards[0].username != "coach" || awards[0].award.AchievementTypeID != 68 ||
		awards[0].award.TeamID != 10 || awards[0].award.SeasonID != 4 {
		t.Fatalf("unexpected poll award: %+v", awards)
	}
	for _, tc := range []struct {
		name string
		edit func(*structs.CollegeTeam)
	}{
		{"AI team", func(t *structs.CollegeTeam) { t.IsUserCoached = false }},
		{"AI coach", func(t *structs.CollegeTeam) { t.Coach = " AI " }},
		{"missing coach", func(t *structs.CollegeTeam) { t.Coach = " " }},
		{"other league", func(t *structs.CollegeTeam) { t.LeagueID = 2 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			changed := team
			tc.edit(&changed)
			if got := collegePollAchievements(poll, map[uint]structs.CollegeTeam{10: changed}); len(got) != 0 {
				t.Fatalf("unexpected award: %+v", got)
			}
		})
	}
	poll.Rank1ID = 0
	if got := collegePollAchievements(poll, teams); len(got) != 0 {
		t.Fatalf("empty poll awarded: %+v", got)
	}
}

func TestDraftDevelopmentAchievements(t *testing.T) {
	pick := structs.DraftPick{DrafteeID: 8, DraftRound: 1}
	standing := structs.CollegeStandings{BaseStandings: structs.BaseStandings{
		TeamID: 12, LeagueID: 1, SeasonID: 4, Season: 2028, Coach: " coach ",
	}}
	standings := map[uint]structs.CollegeStandings{12: standing}
	player := structs.CollegePlayer{Model: gorm.Model{ID: 8}, BasePlayer: structs.BasePlayer{TeamID: 12, LeagueID: 1}}
	check := func(awards []PendingAchievement, err error) {
		t.Helper()
		if err != nil || len(awards) != 1 || awards[0].username != "coach" ||
			awards[0].award.AchievementTypeID != 36 || awards[0].award.TeamID != 12 ||
			awards[0].award.SeasonID != 4 || awards[0].award.Replacements["Season"] != "2028" {
			t.Fatalf("unexpected awards: %+v, %v", awards, err)
		}
	}
	check(draftDevelopmentAchievements(pick, player, structs.DraftablePlayer{}, standings))
	graduate := structs.DraftablePlayer{Model: gorm.Model{ID: 8}, CollegeID: 12, DraftablePlayerType: 1}
	check(draftDevelopmentAchievements(pick, structs.CollegePlayer{}, graduate, standings))

	for _, invalid := range []structs.DraftPick{
		{DrafteeID: 8, DraftRound: 2},
		{DrafteeID: 8, DraftRound: 1, IsVoid: true},
		{DraftRound: 1},
	} {
		if awards, err := draftDevelopmentAchievements(invalid, player, graduate, standings); err != nil || len(awards) != 0 {
			t.Fatalf("ineligible pick awarded: %+v, %v", awards, err)
		}
	}
	player.TeamID = 13
	player.PreviousTeamID = 12
	if awards, err := draftDevelopmentAchievements(pick, player, structs.DraftablePlayer{}, standings); err != nil || len(awards) != 0 {
		t.Fatalf("previous team must not receive transferred player's award: %+v, %v", awards, err)
	}
	newStanding := standing
	newStanding.TeamID, newStanding.Coach = 13, "new coach"
	standings[13] = newStanding
	if awards, err := draftDevelopmentAchievements(pick, player, structs.DraftablePlayer{}, standings); err != nil ||
		len(awards) != 1 || awards[0].username != "new coach" || awards[0].award.TeamID != 13 {
		t.Fatalf("draft-time team should receive the award: %+v, %v", awards, err)
	}
	standing.Coach = " AI "
	standings[12] = standing
	if awards, err := draftDevelopmentAchievements(pick, structs.CollegePlayer{}, graduate, standings); err != nil || len(awards) != 0 {
		t.Fatalf("AI coach awarded: %+v, %v", awards, err)
	}
	standing.Coach, standing.Season = "coach", 0
	standings[12] = standing
	if _, err := draftDevelopmentAchievements(pick, structs.CollegePlayer{}, graduate, standings); err == nil {
		t.Fatal("expected an error for missing season year")
	}
}

func TestQualifiesForExpensiveCut(t *testing.T) {
	player := structs.ProfessionalPlayer{Model: gorm.Model{ID: 8}, BasePlayer: structs.BasePlayer{TeamID: 12}}
	contract := structs.ProContract{
		Model: gorm.Model{ID: 3}, PlayerID: 8, TeamID: 12, IsActive: true, Y1BaseSalary: 10,
	}
	if !qualifiesForExpensiveCut(player, contract, false) {
		t.Fatal("a $10M active contract cut should qualify")
	}
	if qualifiesForExpensiveCut(player, contract, true) {
		t.Fatal("placing a player on waivers should not qualify")
	}
	for _, tc := range []struct {
		name string
		edit func(*structs.ProContract)
	}{
		{"below threshold", func(c *structs.ProContract) { c.Y1BaseSalary = 9.99 }},
		{"inactive", func(c *structs.ProContract) { c.IsActive = false }},
		{"already cut", func(c *structs.ProContract) { c.IsCut = true }},
		{"different player", func(c *structs.ProContract) { c.PlayerID = 9 }},
		{"different team", func(c *structs.ProContract) { c.TeamID = 13 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			changed := contract
			tc.edit(&changed)
			if qualifiesForExpensiveCut(player, changed, false) {
				t.Fatal("ineligible cut qualified")
			}
		})
	}
}

func TestCollegeGameAchievements(t *testing.T) {
	base := structs.CollegeGame{
		Model: gorm.Model{ID: 1},
		BaseGame: structs.BaseGame{
			LeagueID: 1, SeasonID: 2, GameComplete: true,
			HomeTeamID: 10, AwayTeamID: 20,
			HomeTeamCoach: "home", AwayTeamCoach: "away", AwayTeamWin: true,
		},
	}

	t.Run("conference winner", func(t *testing.T) {
		game := base
		game.IsConferenceTournament = true
		game.GameTitle = "Hockey East Conference Finals"
		awards, err := collegeGameAchievements(game, 2026)
		if err != nil || len(awards) != 1 {
			t.Fatalf("got %+v, %v", awards, err)
		}
		if awards[0].username != "away" || awards[0].award.AchievementTypeID != 15 ||
			awards[0].award.TeamID != 20 || awards[0].award.Replacements["Conference"] != "Hockey East" {
			t.Fatalf("unexpected award: %+v", awards[0])
		}
		game.GameTitle = "Hockey East Conference Semifinals"
		awards, err = collegeGameAchievements(game, 2026)
		if err != nil || len(awards) != 0 {
			t.Fatalf("semifinal awarded: %+v, %v", awards, err)
		}
	})
	t.Run("frozen four and AI", func(t *testing.T) {
		game := base
		game.IsPlayoffGame = true
		game.GameTitle = "2026 SimCHL Frozen Four Semifinal"
		game.HomeTeamCoach = "ai"
		awards, err := collegeGameAchievements(game, 2026)
		if err != nil || len(awards) != 1 || awards[0].username != "away" || awards[0].award.AchievementTypeID != 89 {
			t.Fatalf("got %+v, %v", awards, err)
		}
	})
	t.Run("national champion", func(t *testing.T) {
		game := base
		game.IsNationalChampionship = true
		awards, err := collegeGameAchievements(game, 2026)
		if err != nil || len(awards) != 1 || awards[0].username != "away" || awards[0].award.AchievementTypeID != 4 {
			t.Fatalf("got %+v, %v", awards, err)
		}
		game.GameComplete = false
		awards, err = collegeGameAchievements(game, 2026)
		if err != nil || len(awards) != 0 {
			t.Fatalf("unfinished game awarded: %+v, %v", awards, err)
		}
	})
	t.Run("blowout and developer", func(t *testing.T) {
		game := base
		game.HomeTeamCoach = "TuscanSota"
		game.HomeTeamScore, game.AwayTeamScore = 1, 11
		awards, err := collegeGameAchievements(game, 2026)
		if err != nil || len(awards) != 3 ||
			awards[0].award.AchievementTypeID != 100 || awards[0].username != "away" ||
			awards[1].award.AchievementTypeID != 101 || awards[1].username != "TuscanSota" ||
			awards[2].award.AchievementTypeID != 112 || awards[2].username != "away" {
			t.Fatalf("got %+v, %v", awards, err)
		}
	})
	t.Run("invitational", func(t *testing.T) {
		game := base
		game.IsInvitational = true
		game.GameTitle = "2026 Beanpot - Finals"
		awards, err := collegeGameAchievements(game, 2026)
		if err != nil || len(awards) != 1 || awards[0].award.AchievementTypeID != 47 {
			t.Fatalf("got %+v, %v", awards, err)
		}
		game.GameTitle = "2026 Beanpot - Consolation"
		awards, err = collegeGameAchievements(game, 2026)
		if err != nil || len(awards) != 0 {
			t.Fatalf("consolation awarded: %+v, %v", awards, err)
		}
	})
}

func TestProfessionalChampionAchievements(t *testing.T) {
	team := structs.ProfessionalTeam{
		Model:    gorm.Model{ID: 9},
		BaseTeam: structs.BaseTeam{Coach: "AI"},
		Owner:    "owner", GM: "gm", Scout: "owner", Marketing: "",
	}

	awards := professionalChampionAchievements(team, 2, 2026)
	if len(awards) != 2 || awards[0].username != "owner" || awards[1].username != "gm" {
		t.Fatalf("unexpected staff: %+v", awards)
	}
	for _, pending := range awards {
		if pending.award.AchievementTypeID != 8 || pending.award.TeamID != 9 ||
			pending.award.SeasonID != 2 || pending.award.Replacements["Season"] != "2026" {
			t.Fatalf("unexpected award: %+v", pending)
		}
	}

}

func TestExpensiveContractAchievements(t *testing.T) {
	team := structs.ProfessionalTeam{
		Model: gorm.Model{ID: 9}, BaseTeam: structs.BaseTeam{Coach: "AI"},
		Owner: "owner", GM: "gm", Scout: "owner",
	}
	for _, tc := range []struct {
		name      string
		length    int
		salaries  [5]float32
		want      int
		wantError bool
	}{
		{"exact threshold", 2, [5]float32{13, 11}, 0, false},
		{"above threshold", 2, [5]float32{15, 10}, 2, false},
		{"below threshold despite high year", 2, [5]float32{20, 3}, 0, false},
		{"invalid length", 0, [5]float32{}, 0, true},
		{"negative salary", 1, [5]float32{-1}, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			awards, err := expensiveContractAchievements(team, 2, tc.length, tc.salaries)
			if (err != nil) != tc.wantError || len(awards) != tc.want {
				t.Fatalf("awards=%+v err=%v", awards, err)
			}
			for _, award := range awards {
				if award.award.AchievementTypeID != 120 || award.award.TeamID != 9 || award.award.SeasonID != 2 {
					t.Fatalf("unexpected award: %+v", award)
				}
			}
		})
	}
}
