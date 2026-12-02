package managers

import (
	"testing"

	"github.com/CalebRose/SimHockey/structs"
)

func TestIsTeamAvailableForInvitational(t *testing.T) {
	tests := []struct {
		name     string
		slots    map[uint]map[uint]map[string]bool
		teamID   uint
		week     uint
		expected bool
	}{
		{name: "untracked team is available", slots: map[uint]map[uint]map[string]bool{}, teamID: 1, week: 3, expected: true},
		{name: "A slot is occupied", slots: map[uint]map[uint]map[string]bool{1: {3: {"A": true}}}, teamID: 1, week: 3},
		{name: "B slot is occupied", slots: map[uint]map[uint]map[string]bool{1: {3: {"B": true}}}, teamID: 1, week: 3},
		{name: "C slot is occupied", slots: map[uint]map[uint]map[string]bool{1: {3: {"C": true}}}, teamID: 1, week: 3},
		{name: "another week is available", slots: map[uint]map[uint]map[string]bool{1: {3: {"A": true}}}, teamID: 1, week: 4, expected: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := isTeamAvailableForInvitational(test.slots, test.teamID, test.week); got != test.expected {
				t.Fatalf("isTeamAvailableForInvitational() = %t, want %t", got, test.expected)
			}
		})
	}
}

func TestHasScheduledInvitational(t *testing.T) {
	games := []structs.CollegeGame{
		{IsInvitational: true, InvitationalID: 2, BaseGame: structs.BaseGame{SeasonID: 2026}},
	}

	if !hasScheduledInvitational(games, 2, 2026) {
		t.Fatal("expected matching invitational and season to be found")
	}
	if hasScheduledInvitational(games, 3, 2026) {
		t.Fatal("unexpected match for a different invitational")
	}
	if hasScheduledInvitational(games, 2, 2027) {
		t.Fatal("unexpected match for a different season")
	}
}

func TestCountsTowardGameLimit(t *testing.T) {
	if !countsTowardGameLimit("A") || !countsTowardGameLimit("B") {
		t.Fatal("A and B day games must count toward the game limit")
	}
	if countsTowardGameLimit("C") {
		t.Fatal("C day games must not count toward the game limit")
	}
}

func TestIsOOCScheduleWeek(t *testing.T) {
	for _, week := range []int{1, 17} {
		if !isOOCScheduleWeek(week) {
			t.Errorf("week %d should be in the OOC schedule range", week)
		}
	}
	for _, week := range []int{0, 18, 24, 25} {
		if isOOCScheduleWeek(week) {
			t.Errorf("week %d should be outside the OOC schedule range", week)
		}
	}
}

func TestCanScheduleMatchupConferenceRules(t *testing.T) {
	history := make(map[teamPair]matchupRecord)
	independentA := structs.CollegeTeam{ID: 1, ConferenceID: 7}
	independentB := structs.CollegeTeam{ID: 2, ConferenceID: 7}
	conferenceA := structs.CollegeTeam{ID: 3, ConferenceID: 1}
	conferenceB := structs.CollegeTeam{ID: 4, ConferenceID: 1}

	if !canScheduleMatchup(independentA, independentB, history, nil, false) {
		t.Fatal("independent teams should be allowed to play each other")
	}
	if canScheduleMatchup(conferenceA, conferenceB, history, nil, true) {
		t.Fatal("teams from the same non-independent conference must not play")
	}
}

func TestMatchupLimitsAndHomeAwayBalance(t *testing.T) {
	history := make(map[teamPair]matchupRecord)
	independentA := structs.CollegeTeam{ID: 1, ConferenceID: 7}
	independentB := structs.CollegeTeam{ID: 2, ConferenceID: 7}
	crossConferenceA := structs.CollegeTeam{ID: 3, ConferenceID: 1}
	crossConferenceB := structs.CollegeTeam{ID: 4, ConferenceID: 2}
	userTeams := map[uint]bool{}
	homeGames := map[uint]int{}
	awayGames := map[uint]int{}

	for game := 0; game < 8; game++ {
		if !canScheduleMatchup(independentA, independentB, history, nil, true) {
			t.Fatalf("independent matchup %d should be allowed", game+1)
		}
		home, away := chooseHomeAway(independentA, independentB, userTeams, homeGames, awayGames, history)
		homeGames[home.ID]++
		awayGames[away.ID]++
		recordMatchup(home.ID, away.ID, history)
	}
	independentRecord := history[makeTeamPair(independentA.ID, independentB.ID)]
	if independentRecord.games != 8 || independentRecord.firstTeamHome != 4 || independentRecord.secondTeamHome != 4 {
		t.Fatalf("independent matchup record = %+v, want 8 games split 4 home each", independentRecord)
	}
	if canScheduleMatchup(independentA, independentB, history, nil, true) {
		t.Fatal("independent matchup should be capped at eight games")
	}

	if !canScheduleMatchup(crossConferenceA, crossConferenceB, history, nil, true) {
		t.Fatal("cross-conference matchup should be allowed initially")
	}
	recordMatchup(crossConferenceA.ID, crossConferenceB.ID, history)
	home, away := chooseHomeAway(crossConferenceA, crossConferenceB, userTeams, homeGames, awayGames, history)
	if home.ID != crossConferenceB.ID || away.ID != crossConferenceA.ID {
		t.Fatalf("second cross-conference game should reverse home and away: home=%d away=%d", home.ID, away.ID)
	}
	recordMatchup(home.ID, away.ID, history)
	if canScheduleMatchup(crossConferenceA, crossConferenceB, history, nil, true) {
		t.Fatal("cross-conference matchup should be capped at two games")
	}
}

func TestBalanceMatchupHomeAwaySwapsInvitationalTeams(t *testing.T) {
	history := make(map[teamPair]matchupRecord)
	recordMatchup(1, 2, history)
	game := structs.CollegeGame{
		BaseGame: structs.BaseGame{
			HomeTeamID:    1,
			HomeTeam:      "ONE",
			HomeTeamCoach: "Coach One",
			AwayTeamID:    2,
			AwayTeam:      "TWO",
			AwayTeamCoach: "Coach Two",
		},
	}

	balanceMatchupHomeAway(&game, history)
	if game.HomeTeamID != 2 || game.HomeTeam != "TWO" || game.HomeTeamCoach != "Coach Two" {
		t.Fatalf("second game should reverse home team: %+v", game.BaseGame)
	}
	if game.AwayTeamID != 1 || game.AwayTeam != "ONE" || game.AwayTeamCoach != "Coach One" {
		t.Fatalf("second game should reverse away team: %+v", game.BaseGame)
	}
}
