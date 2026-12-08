package managers

import (
	"errors"
	"testing"

	"github.com/CalebRose/SimHockey/structs"
	"gorm.io/gorm"
)

func TestSelectRegularConferenceChampion(t *testing.T) {
	standings := []structs.CollegeStandings{
		{Model: gorm.Model{ID: 1}, BaseStandings: structs.BaseStandings{TeamID: 1}},
		{Model: gorm.Model{ID: 2}, BaseStandings: structs.BaseStandings{TeamID: 2}},
	}
	game := func(home, away, hs, as uint, conference bool) structs.CollegeGame {
		return structs.CollegeGame{BaseGame: structs.BaseGame{
			HomeTeamID: home, AwayTeamID: away, HomeTeamScore: hs, AwayTeamScore: as,
			HomeTeamWin: hs > as, AwayTeamWin: as > hs, GameComplete: true, IsConference: conference,
		}}
	}
	noFlip := func(int) (int, error) { return 0, errors.New("unexpected coin flip") }
	t.Run("head to head goals before common opponents", func(t *testing.T) {
		games := []structs.CollegeGame{
			game(1, 2, 4, 1, true), game(2, 1, 2, 0, true),
			game(1, 3, 0, 1, false), game(2, 3, 1, 2, false),
		}
		winner, err := selectRegularConferenceChampion(standings, games, noFlip)
		if err != nil || winner.TeamID != 1 {
			t.Fatalf("got team %d, %v", winner.TeamID, err)
		}
	})
	t.Run("common opponent wins", func(t *testing.T) {
		games := []structs.CollegeGame{
			game(1, 2, 2, 1, true), game(2, 1, 1, 0, true),
			game(1, 3, 4, 3, false), game(2, 3, 4, 5, false),
		}
		winner, err := selectRegularConferenceChampion(standings, games, noFlip)
		if err != nil || winner.TeamID != 1 {
			t.Fatalf("got team %d, %v", winner.TeamID, err)
		}
	})
	t.Run("common opponent goals", func(t *testing.T) {
		games := []structs.CollegeGame{
			game(1, 2, 1, 0, true), game(2, 1, 1, 0, true),
			game(1, 3, 2, 0, false), game(2, 3, 1, 0, false),
			game(2, 4, 1, 2, false),
		}
		winner, err := selectRegularConferenceChampion(standings, games, noFlip)
		if err != nil || winner.TeamID != 1 {
			t.Fatalf("got team %d, %v", winner.TeamID, err)
		}
	})
	t.Run("three team tie", func(t *testing.T) {
		three := append(append([]structs.CollegeStandings(nil), standings...),
			structs.CollegeStandings{Model: gorm.Model{ID: 3}, BaseStandings: structs.BaseStandings{TeamID: 3}})
		games := []structs.CollegeGame{
			game(1, 2, 1, 0, true), game(2, 3, 1, 0, true), game(3, 1, 1, 0, true),
		}
		winner, err := selectRegularConferenceChampion(three, games, func(n int) (int, error) {
			if n != 3 {
				t.Fatalf("got %d candidates", n)
			}
			return 2, nil
		})
		if err != nil || winner.TeamID != 3 {
			t.Fatalf("got team %d, %v", winner.TeamID, err)
		}
	})
	t.Run("persist coin flip", func(t *testing.T) {
		games := []structs.CollegeGame{game(1, 2, 1, 0, true), game(2, 1, 1, 0, true)}
		winner, err := selectRegularConferenceChampion(standings, games, func(n int) (int, error) {
			if n != 2 {
				t.Fatalf("got %d candidates", n)
			}
			return 1, nil
		})
		if err != nil || winner.TeamID != 2 {
			t.Fatalf("got team %d, %v", winner.TeamID, err)
		}
		previous := append([]structs.CollegeStandings(nil), standings...)
		previous[1].IsRegularConferenceChampion = true
		winner, err = selectRegularConferenceChampion(previous, games, noFlip)
		if err != nil || winner.TeamID != 2 {
			t.Fatalf("persisted winner: %d, %v", winner.TeamID, err)
		}
	})
	t.Run("incomplete games fail", func(t *testing.T) {
		g := game(1, 2, 1, 0, true)
		g.GameComplete = false
		if _, err := selectRegularConferenceChampion(standings, []structs.CollegeGame{g}, noFlip); err == nil {
			t.Fatal("incomplete schedule should fail")
		}
	})
}
