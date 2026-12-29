package engine

import (
	"fmt"
	"math"
	"math/rand"
	"reflect"
	"testing"

	"github.com/CalebRose/SimHockey/structs"
)

func shotTelemetryFixture(enabled bool) GameState {
	shooter := &GamePlayer{
		ID: 11, BasePlayer: structs.BasePlayer{TeamID: 1, Team: "Test Team"},
		OneTimerMod: 0.6, CloseShotAccMod: 1e9, CloseShotPowerMod: 1e9,
	}
	goalie := &GamePlayer{ID: 21, BasePlayer: structs.BasePlayer{TeamID: 2}}
	gs := GameState{
		GameID: 42, HomeTeamID: 1, AwayTeamID: 2, IsCollegeGame: true,
		Period: 2, TimeOnClock: 300, PuckLocation: AwayGoal,
		PuckCarrier: shooter, AssistingPlayer: &GamePlayer{ID: 12},
		Momentum: initialMomentum + 0.85, ConsecutivePasses: 6,
		HomeStrategy: GamePlaybook{Forwards: []LineStrategy{{}}, Defenders: []LineStrategy{{}}},
		AwayStrategy: GamePlaybook{
			Forwards: []LineStrategy{{}}, Defenders: []LineStrategy{{}},
			Goalies: []LineStrategy{{Players: []*GamePlayer{goalie}}},
		},
	}
	if enabled {
		gs.ShotTelemetry = &ShotTelemetryCollector{}
	}
	return gs
}

func assertShotContextReset(t *testing.T, gs *GameState) {
	t.Helper()
	if gs.Momentum != initialMomentum || gs.ConsecutivePasses != 0 || gs.AssistingPlayer.ID != 0 {
		t.Fatalf("shot did not clear passing context: momentum=%v passes=%d assister=%d",
			gs.Momentum, gs.ConsecutivePasses, gs.AssistingPlayer.ID)
	}
}

func TestShotTelemetryGoalSnapshotsBeforeReset(t *testing.T) {
	gs := shotTelemetryFixture(true)
	HandleShot(&gs, true)
	if len(gs.ShotTelemetry.Shots) != 1 {
		t.Fatalf("got %d telemetry rows, want 1", len(gs.ShotTelemetry.Shots))
	}
	shot := gs.ShotTelemetry.Shots[0]
	assertShotContextReset(t, &gs)
	if shot.Outcome != "goal" || shot.ShotNumber != 1 || shot.ShooterID != 11 ||
		shot.GoalieID != 21 || shot.AssistingPlayerID != 12 || shot.TeamID != 1 || shot.TeamName != "Test Team" {
		t.Fatalf("incorrect shot identities or outcome: %+v", shot)
	}
	if shot.Momentum != initialMomentum+0.85 || shot.ConsecutivePasses != 6 || shot.EffectivePasses != 4 ||
		!shot.ShotQualityChecked || math.Abs(shot.ShotBonus-0.3825) > 1e-12 {
		t.Fatalf("incorrect pre-shot state: %+v", shot)
	}
	if gs.Momentum != initialMomentum || shot.PlayNumber < 1 || shot.PlayNumber > len(gs.Collector.PlayByPlays) {
		t.Fatalf("missing reset or play link: momentum %v, telemetry %+v", gs.Momentum, shot)
	}
	play := gs.Collector.PlayByPlays[shot.PlayNumber-1]
	if play.Outcome != ShotOnGoalID || play.PuckCarrierID != shot.ShooterID || play.AssistingPlayerID != shot.AssistingPlayerID {
		t.Fatalf("telemetry linked to wrong play: %+v", play)
	}

	unassisted := shotTelemetryFixture(true)
	unassisted.AssistingPlayer = &GamePlayer{}
	HandleShot(&unassisted, true)
	if got := unassisted.ShotTelemetry.Shots[0]; got.Outcome != "goal" || got.AssistingPlayerID != 0 {
		t.Fatalf("incorrect unassisted goal telemetry: %+v", got)
	}
}

func TestRecoveryDoesNotCreateAssistedGoal(t *testing.T) {
	gs := shotTelemetryFixture(true)
	shooter := gs.PuckCarrier
	gs.PuckCarrier = &GamePlayer{ID: 12, BasePlayer: structs.BasePlayer{TeamID: 1}, PassMod: 1}
	gs.AssistingPlayer = &GamePlayer{}
	gs.ResetMomentum()
	gs.ConsecutivePasses = 0
	gs.SetPuckBearer(shooter, false, false)
	HandleShot(&gs, true)
	shot := gs.ShotTelemetry.Shots[0]
	if shot.Outcome != "goal" || shot.AssistingPlayerID != 0 || shot.ShotBonus != 0 || shot.ConsecutivePasses != 0 {
		t.Fatalf("non-pass recovery created passing credit: %+v", shot)
	}
}

func TestZeroPassStreakAcrossTeamsAndCompletedPass(t *testing.T) {
	gs := shotTelemetryFixture(true)
	homeShooter := gs.PuckCarrier
	homeTeammate := &GamePlayer{ID: 12, BasePlayer: structs.BasePlayer{TeamID: 1}, CloseShotAccMod: 1e9, CloseShotPowerMod: 1e9}
	awayShooter := &GamePlayer{ID: 31, BasePlayer: structs.BasePlayer{TeamID: 2}, CloseShotAccMod: 1e9, CloseShotPowerMod: 1e9}
	gs.HomeStrategy.Goalies = []LineStrategy{{Players: []*GamePlayer{{ID: 41, BasePlayer: structs.BasePlayer{TeamID: 1}}}}}
	gs.ConsecutivePasses = 0

	HandleShot(&gs, true)
	gs.SetPuckBearer(homeShooter, false, false)
	gs.Period = 3
	HandleShot(&gs, true)
	gs.SetPuckBearer(awayShooter, false, false)
	HandleShot(&gs, true)

	if gs.zeroPassShotStreaks[1] != 2 || gs.zeroPassShotStreaks[2] != 1 {
		t.Fatalf("streaks after goals and possession changes = %v", gs.zeroPassShotStreaks)
	}
	gs.SetPuckBearer(homeShooter, false, false)
	gs.SetPuckBearer(homeTeammate, false, true)
	if gs.zeroPassShotStreaks[1] != 0 || gs.zeroPassShotStreaks[2] != 1 {
		t.Fatalf("completed pass did not reset only its own team: %v", gs.zeroPassShotStreaks)
	}
	HandleShot(&gs, true)
	gs.SetPuckBearer(homeShooter, false, false)
	HandleShot(&gs, true)

	for i, want := range [][2]uint{{0, 1}, {1, 2}, {0, 1}, {0, 0}, {0, 1}} {
		shot := gs.ShotTelemetry.Shots[i]
		if shot.ZeroPassStreakBefore != want[0] || shot.ZeroPassStreakAfter != want[1] {
			t.Errorf("shot %d streak = %d -> %d, want %d -> %d",
				i+1, shot.ZeroPassStreakBefore, shot.ZeroPassStreakAfter, want[0], want[1])
		}
	}
}

func TestZeroPassStreakCountsAllShotOutcomes(t *testing.T) {
	t.Setenv("GODEBUG", "randseednop=0")
	for _, outcome := range []string{"goal", "blocked", "missed", "saved"} {
		t.Run(outcome, func(t *testing.T) {
			rand.Seed(1)
			gs := shotTelemetryFixture(true)
			gs.ConsecutivePasses = 0
			gs.zeroPassShotStreaks = map[uint16]uint{1: 1}
			switch outcome {
			case "blocked":
				gs.AwayStrategy.Forwards[0].Players = []*GamePlayer{{
					ID: 22, BasePlayer: structs.BasePlayer{TeamID: 2, InjuryRating: 255}, ShotblockingMod: 1e9,
				}}
			case "missed":
				rand.Seed(2)
				gs.PuckCarrier.CloseShotAccMod = 0
				gs.HomeStrategy.Forwards[0].Players = []*GamePlayer{gs.PuckCarrier}
			case "saved":
				gs.AwayStrategy.Forwards[0].Players = []*GamePlayer{{
					ID: 22, BasePlayer: structs.BasePlayer{TeamID: 2, InjuryRating: 255}, ShotblockingMod: -0.99,
				}}
				gs.AwayStrategy.Goalies[0].Players[0].StrengthMod = 1e12
			}
			HandleShot(&gs, true)
			shot := gs.ShotTelemetry.Shots[0]
			if shot.Outcome != outcome || shot.ZeroPassStreakBefore != 1 || shot.ZeroPassStreakAfter != 2 {
				t.Fatalf("unexpected shot outcome or streak: %+v", shot)
			}
		})
	}
}

func TestZeroPassStreakTrackedWithoutTelemetry(t *testing.T) {
	gs := shotTelemetryFixture(false)
	gs.ConsecutivePasses = 0
	HandleShot(&gs, true)
	if gs.ShotTelemetry != nil || gs.zeroPassShotStreaks[1] != 1 {
		t.Fatalf("zero-pass streak not tracked without telemetry: %v", gs.zeroPassShotStreaks)
	}
}

func TestZeroPassShotScoringPenalty(t *testing.T) {
	for _, tc := range []struct {
		streak uint
		want   float64
	}{{0, 0}, {1, 0}, {2, 0.5}, {4, 0.5}, {5, 1}, {7, 1}, {8, 1.5}, {100, 1.5}} {
		if got := zeroPassShotScoringPenalty(tc.streak); got != tc.want {
			t.Errorf("streak %d: scoring penalty = %v, want %v", tc.streak, got, tc.want)
		}
	}
}

func TestZeroPassStreakAffectsScoringNotSelection(t *testing.T) {
	t.Setenv("GODEBUG", "randseednop=0")
	for _, tc := range []struct {
		name                 string
		home, close, college bool
	}{
		{"home-close-college", true, true, true},
		{"away-long-college", false, false, true},
		{"away-close-pro", false, true, false},
		{"home-long-pro", true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			newGame := func(own, opponent uint, pass, telemetry bool) GameState {
				gs := shotTelemetryFixture(telemetry)
				gs.IsCollegeGame = tc.college
				gs.ConsecutivePasses = 0
				gs.Momentum = initialMomentum
				gs.AssistingPlayer = &GamePlayer{}
				gs.HomeStrategy.Goalies = []LineStrategy{{Players: []*GamePlayer{{
					ID: 41, BasePlayer: structs.BasePlayer{TeamID: 1, InjuryRating: 255},
				}}}}
				gs.AwayStrategy.Goalies[0].Players[0].InjuryRating = 255
				shooterTeam, defenderTeam := uint16(1), uint16(2)
				if !tc.home {
					shooterTeam, defenderTeam = 2, 1
					gs.PuckLocation = HomeGoal
				}
				if !tc.close {
					if tc.home {
						gs.PuckLocation = AwayZone
					} else {
						gs.PuckLocation = HomeZone
					}
				}
				shooter := &GamePlayer{
					ID: 11, BasePlayer: structs.BasePlayer{TeamID: shooterTeam},
					CloseShotAccMod: 1e9, LongShotAccMod: 1e9,
				}
				gs.PuckCarrier = shooter
				gs.zeroPassShotStreaks = map[uint16]uint{shooterTeam: own, defenderTeam: opponent}
				defender := &GamePlayer{
					ID: 22, BasePlayer: structs.BasePlayer{TeamID: defenderTeam, InjuryRating: 255},
					ShotblockingMod: -0.99,
				}
				if tc.home {
					gs.AwayStrategy.Forwards[0].Players = []*GamePlayer{defender}
				} else {
					gs.HomeStrategy.Forwards[0].Players = []*GamePlayer{defender}
				}
				if pass {
					teammate := &GamePlayer{
						ID: 12, BasePlayer: structs.BasePlayer{TeamID: shooterTeam},
						CloseShotAccMod: 1e9, LongShotAccMod: 1e9,
					}
					gs.SetPuckBearer(teammate, false, true)
				}
				return gs
			}
			run := func(seed int64, own, opponent uint, pass bool) ShotTelemetry {
				gs := newGame(own, opponent, pass, true)
				rand.Seed(seed)
				HandleShot(&gs, tc.close)
				return gs.ShotTelemetry.Shots[0]
			}

			gs := newGame(0, 0, false, true)
			allocation := structs.Allocations{AGZShot: 15, AGZPass: 15, AZShot: 15, AZPass: 15}
			gs.PuckCarrier.Allocations = allocation
			gs.HomeStrategy.Forwards[0].Allocations = allocation
			gs.AwayStrategy.Forwards[0].Allocations = allocation
			baselineWeights := calculateOffensiveEventWeights(&gs)
			if baselineWeights.ShotWeight < 20 {
				t.Fatalf("shot weight too small to detect dampening: %+v", baselineWeights)
			}
			gs.zeroPassShotStreaks[gs.PuckCarrier.TeamID] = 4
			if got := calculateOffensiveEventWeights(&gs); got != baselineWeights {
				t.Fatalf("streak changed shot selection: got %+v, want %+v", got, baselineWeights)
			}

			seenHalf, seenOne, seenOneAndHalf := false, false, false
			for seed := int64(1); seed <= 4096 && !(seenHalf && seenOne && seenOneAndHalf); seed++ {
				base := run(seed, 0, 0, false)
				other := run(seed, 0, 8, false)
				if base.Outcome != other.Outcome {
					t.Fatalf("seed %d: opponent streak changed shot outcome", seed)
				}
				reset := run(seed, 8, 8, true)
				passBaseline := run(seed, 0, 8, true)
				if reset.Outcome != passBaseline.Outcome || reset.ZeroPassStreakBefore != 0 {
					t.Fatalf("seed %d: completed pass did not reset the scoring penalty", seed)
				}

				half := run(seed, 2, 0, false)
				one := run(seed, 5, 0, false)
				oneAndHalf := run(seed, 8, 0, false)
				if !oneAndHalf.ShotQualityChecked {
					continue
				}
				if !base.ShotQualityChecked || !half.ShotQualityChecked || !one.ShotQualityChecked {
					t.Fatalf("seed %d: higher streak reduced the chance of a block", seed)
				}
				if base.Outcome == "saved" && half.Outcome == "goal" ||
					half.Outcome == "saved" && one.Outcome == "goal" ||
					one.Outcome == "saved" && oneAndHalf.Outcome == "goal" {
					t.Fatalf("seed %d: scoring penalty increased goal chance", seed)
				}
				seenHalf = seenHalf || (base.Outcome == "goal" && half.Outcome == "saved")
				seenOne = seenOne || (half.Outcome == "goal" && one.Outcome == "saved")
				seenOneAndHalf = seenOneAndHalf || (one.Outcome == "goal" && oneAndHalf.Outcome == "saved")
			}
			if !seenHalf || !seenOne || !seenOneAndHalf {
				t.Fatalf("did not observe all scoring penalty tiers: half=%t one=%t oneAndHalf=%t",
					seenHalf, seenOne, seenOneAndHalf)
			}

			rand.Seed(42)
			withTelemetry := newGame(4, 0, false, true)
			HandleShot(&withTelemetry, tc.close)
			rand.Seed(42)
			withoutTelemetry := newGame(4, 0, false, false)
			HandleShot(&withoutTelemetry, tc.close)
			if !reflect.DeepEqual(withTelemetry.Collector, withoutTelemetry.Collector) {
				t.Fatal("enabling telemetry changed shot resolution")
			}
		})
	}
}

func TestShotBlockChanceByZeroPassStreak(t *testing.T) {
	base := 3.0 / 19.0
	for _, tc := range []struct {
		name     string
		modifier float64
		streak   uint
		want     float64
	}{
		{"first shot", 0, 0, base},
		{"second shot", 0, 1, base + 0.04},
		{"third shot", 0, 2, base + 0.08},
		{"below cap", 0, 3, base + 0.12},
		{"cap", 0, 4, base + 0.16},
		{"above cap", 0, 5, base + 0.16},
		{"maximum streak", 0, ^uint(0), base + 0.16},
		{"zero baseline", -0.99, 1, 0.04},
		{"total chance capped", math.Exp((19*0.9-3)/ScaleFactor) - 1, 4, 1},
		{"certain block", 1e9, 4, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := shotBlockChance(tc.modifier, tc.streak)
			if math.Abs(got-tc.want) > 1e-12 {
				t.Fatalf("block chance = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestShotBlockRollUsesAdjustedChance(t *testing.T) {
	t.Setenv("GODEBUG", "randseednop=0")
	for _, tc := range []struct {
		modifier  float64
		streak    uint
		threshold float64
	}{
		{0, 0, 17},
		{0, 1, 17 - 19*0.04},
		{0, 3, 17 - 19*0.12},
		{0, 4, 17 - 19*0.16},
		{0, 5, 17 - 19*0.16},
		{0, 10, 17 - 19*0.16},
		{-0.99, 1, 20 - 19*0.04},
		{1e9, 4, 1},
	} {
		for seed := int64(1); seed <= 256; seed++ {
			roll := 1 + 19*rand.New(rand.NewSource(seed)).Float64()
			rand.Seed(seed)
			if got, want := calculateShotBlockWithStreak(tc.modifier, tc.streak), roll >= tc.threshold; got != want {
				t.Fatalf("modifier %v streak %d seed %d: block = %t, want %t",
					tc.modifier, tc.streak, seed, got, want)
			}
		}
	}
}

func TestShotBlockUsesShootingTeamPriorStreak(t *testing.T) {
	t.Setenv("GODEBUG", "randseednop=0")
	newGame := func(ownStreak, opponentStreak uint, completedPass bool) GameState {
		gs := shotTelemetryFixture(true)
		gs.ConsecutivePasses = 0
		gs.zeroPassShotStreaks = map[uint16]uint{1: ownStreak, 2: opponentStreak}
		gs.AwayStrategy.Forwards[0].Players = []*GamePlayer{{
			ID: 22, BasePlayer: structs.BasePlayer{TeamID: 2, InjuryRating: 255},
		}}
		if completedPass {
			teammate := &GamePlayer{
				ID: 12, BasePlayer: structs.BasePlayer{TeamID: 1},
				CloseShotAccMod: 1e9, CloseShotPowerMod: 1e9,
			}
			gs.SetPuckBearer(teammate, false, true)
		}
		return gs
	}
	run := func(seed int64, ownStreak, opponentStreak uint, completedPass bool) ShotTelemetry {
		gs := newGame(ownStreak, opponentStreak, completedPass)
		rand.Seed(seed)
		HandleShot(&gs, true)
		return gs.ShotTelemetry.Shots[0]
	}

	additionalBlocks, additionalCounters := 0, 0
	for seed := int64(1); seed <= 256; seed++ {
		first := run(seed, 0, 0, false)
		streak := run(seed, 5, 0, false)
		otherTeam := run(seed, 0, 5, false)
		afterPass := run(seed, 5, 0, true)
		passBaseline := run(seed, 0, 0, true)

		if first.Outcome == "blocked" && streak.Outcome != "blocked" {
			t.Fatalf("seed %d: higher streak reduced blocking", seed)
		}
		if first.Outcome != "blocked" && streak.Outcome == "blocked" {
			additionalBlocks++
			if !streak.CounterAttackChecked {
				t.Fatalf("seed %d: additional block did not check for a counter", seed)
			}
			if streak.CounterAttack {
				additionalCounters++
			}
		}
		if first.Outcome != otherTeam.Outcome {
			t.Fatalf("seed %d: opponent streak changed shot outcome", seed)
		}
		if afterPass.Outcome != passBaseline.Outcome || afterPass.ZeroPassStreakBefore != 0 {
			t.Fatalf("seed %d: completed pass did not clear the blocking adjustment", seed)
		}
	}
	if additionalBlocks == 0 || additionalCounters == 0 {
		t.Fatal("prior zero-pass shots did not produce both additional blocks and counters")
	}
}

func TestShotTelemetryShootoutAndOptOut(t *testing.T) {
	gs := shotTelemetryFixture(true)
	gs.zeroPassShotStreaks = map[uint16]uint{1: 3}
	HandleShootoutAttempt(&gs)
	if len(gs.ShotTelemetry.Shots) != 1 {
		t.Fatalf("got %d telemetry rows, want 1", len(gs.ShotTelemetry.Shots))
	}

	shot := gs.ShotTelemetry.Shots[0]
	if !shot.IsShootout || shot.Outcome != "goal" || !shot.ShotQualityChecked ||
		math.Abs(shot.ShotBonus-0.5*0.6*ShootoutMomenumModifier) > 1e-12 {
		t.Fatalf("incorrect shootout telemetry: %+v", shot)
	}
	if shot.AssistingPlayerID != 0 || shot.PlayNumber != 1 || gs.HomeTeamShootoutScore != 1 {
		t.Fatalf("incorrect shootout result: %+v", shot)
	}
	if gs.zeroPassShotStreaks[1] != 3 {
		t.Fatal("shootout attempt changed the team's zero-pass streak")
	}

	withoutTelemetry := shotTelemetryFixture(false)
	HandleShot(&withoutTelemetry, true)
	if withoutTelemetry.ShotTelemetry != nil || withoutTelemetry.HomeTeamScore != 1 {
		t.Fatalf("opt-out changed result: %+v", withoutTelemetry)
	}
}

func TestShotTelemetryBlocked(t *testing.T) {
	t.Setenv("GODEBUG", "randseednop=0")
	rand.Seed(1)
	gs := shotTelemetryFixture(true)
	blocker := &GamePlayer{
		ID: 22, BasePlayer: structs.BasePlayer{TeamID: 2, InjuryRating: 255},
		ShotblockingMod: 1e9,
	}
	gs.AwayStrategy.Forwards[0].Players = []*GamePlayer{blocker}
	HandleShot(&gs, true)
	if len(gs.ShotTelemetry.Shots) != 1 {
		t.Fatalf("got %d telemetry rows, want 1", len(gs.ShotTelemetry.Shots))
	}
	shot := gs.ShotTelemetry.Shots[0]
	assertShotContextReset(t, &gs)
	if shot.Outcome != "blocked" || shot.ShotQualityChecked || shot.Momentum != initialMomentum+0.85 ||
		shot.AssistingPlayerID != 0 || shot.PlayNumber != 1 {
		t.Fatalf("incorrect blocked-shot telemetry: %+v", shot)
	}
	if gs.Collector.PlayByPlays[shot.PlayNumber-1].Outcome != ShotBlockedID {
		t.Fatal("blocked shot linked to the wrong play")
	}

	rand.Seed(1)
	withoutTelemetry := shotTelemetryFixture(false)
	withoutTelemetry.AwayStrategy.Forwards[0].Players = []*GamePlayer{{
		ID: 22, BasePlayer: structs.BasePlayer{TeamID: 2, InjuryRating: 255},
		ShotblockingMod: 1e9,
	}}
	HandleShot(&withoutTelemetry, true)
	if !reflect.DeepEqual(gs.Collector, withoutTelemetry.Collector) ||
		gs.Momentum != withoutTelemetry.Momentum || gs.PuckCarrier.ID != withoutTelemetry.PuckCarrier.ID {
		t.Fatal("enabling telemetry changed shot resolution")
	}
}

func TestBlockedShotCounterAttacks(t *testing.T) {
	t.Setenv("GODEBUG", "randseednop=0")
	for _, tc := range []struct {
		name, zone, destination    string
		homeShooter, completedPass bool
		streak, opponentStreak     uint
	}{
		{"away-goal-before-threshold", AwayGoal, AwayZone, true, false, 3, 0},
		{"away-goal-at-threshold", AwayGoal, NeutralZone, true, false, 4, 0},
		{"away-goal-above-threshold", AwayGoal, NeutralZone, true, false, 8, 0},
		{"away-zone-at-threshold", AwayZone, NeutralZone, true, false, 4, 0},
		{"home-goal-before-threshold", HomeGoal, HomeZone, false, false, 3, 0},
		{"home-goal-at-threshold", HomeGoal, NeutralZone, false, false, 4, 0},
		{"home-zone-at-threshold", HomeZone, NeutralZone, false, false, 4, 0},
		{"neutral-zone-away-defender", NeutralZone, HomeZone, true, false, 4, 0},
		{"neutral-zone-home-defender", NeutralZone, AwayZone, false, false, 4, 0},
		{"opponent-streak-does-not-apply", AwayGoal, AwayZone, true, false, 0, 4},
		{"completed-pass-resets-streak", AwayGoal, AwayZone, true, true, 4, 6},
	} {
		t.Run(tc.name, func(t *testing.T) {
			seenCounter, seenNoCounter := false, false
			newGame := func(enabled bool) (GameState, *GamePlayer) {
				gs := shotTelemetryFixture(enabled)
				gs.PuckLocation = tc.zone
				gs.ConsecutivePasses = 0
				blockerTeam := uint16(2)
				if !tc.homeShooter {
					blockerTeam = 1
					gs.PuckCarrier = &GamePlayer{ID: 31, BasePlayer: structs.BasePlayer{TeamID: 2}}
					gs.HomeStrategy.Goalies = []LineStrategy{{Players: []*GamePlayer{{ID: 41, BasePlayer: structs.BasePlayer{TeamID: 1}}}}}
				}
				shooterTeam := gs.PuckCarrier.TeamID
				gs.zeroPassShotStreaks = map[uint16]uint{shooterTeam: tc.streak, blockerTeam: tc.opponentStreak}
				if tc.completedPass {
					gs.SetPuckBearer(&GamePlayer{ID: 12, BasePlayer: structs.BasePlayer{TeamID: shooterTeam}}, false, true)
				}
				blocker := &GamePlayer{
					ID: 22, BasePlayer: structs.BasePlayer{TeamID: blockerTeam, InjuryRating: 255},
					ShotblockingMod: 1e9, AgilityMod: 1, PassMod: 1,
				}
				if tc.homeShooter {
					gs.AwayStrategy.Forwards[0].Players = []*GamePlayer{blocker}
				} else {
					gs.HomeStrategy.Forwards[0].Players = []*GamePlayer{blocker}
				}
				return gs, blocker
			}
			for seed := int64(1); seed <= 64 && !(seenCounter && seenNoCounter); seed++ {
				rand.Seed(seed)
				gs, blocker := newGame(true)
				HandleShot(&gs, tc.zone == HomeGoal || tc.zone == AwayGoal)
				shot := gs.ShotTelemetry.Shots[0]
				if shot.Outcome != "blocked" || !shot.CounterAttackChecked || shot.CounterAttackChance != 24 {
					t.Fatalf("unexpected blocked-shot telemetry: %+v", shot)
				}
				wantBefore, wantAfter := tc.streak, tc.streak+1
				if tc.completedPass {
					wantBefore, wantAfter = 0, 0
				}
				if shot.ZeroPassStreakBefore != wantBefore || shot.ZeroPassStreakAfter != wantAfter ||
					gs.zeroPassShotStreaks[blocker.TeamID] != tc.opponentStreak {
					t.Fatalf("incorrect team streaks: shot=%+v streaks=%v", shot, gs.zeroPassShotStreaks)
				}
				play := gs.Collector.PlayByPlays[shot.PlayNumber-1]
				if play.Outcome != ShotBlockedID || gs.PuckCarrier != blocker ||
					gs.ConsecutivePasses != 0 || gs.AssistingPlayer.ID != 0 {
					t.Fatalf("incorrect possession or passing state after block: %+v", gs)
				}
				if shot.CounterAttack {
					seenCounter = true
					_, wantZoneID := getZoneID(tc.destination, gs.HomeTeamID, gs.AwayTeamID)
					if gs.PuckLocation != tc.destination || gs.Momentum != initialMomentum+0.75 ||
						shot.CounterAttackNextZone != tc.destination || play.NextZoneID != wantZoneID {
						t.Fatalf("counter transition not preserved: zone=%s momentum=%v telemetry=%+v play=%+v",
							gs.PuckLocation, gs.Momentum, shot, play)
					}
				} else {
					seenNoCounter = true
					if gs.PuckLocation != tc.zone || gs.Momentum != initialMomentum ||
						shot.CounterAttackNextZone != "" || play.NextZoneID != 0 {
						t.Fatalf("failed counter changed zone or momentum: zone=%s momentum=%v telemetry=%+v play=%+v",
							gs.PuckLocation, gs.Momentum, shot, play)
					}
				}
				rand.Seed(seed)
				withoutTelemetry, _ := newGame(false)
				HandleShot(&withoutTelemetry, tc.zone == HomeGoal || tc.zone == AwayGoal)
				if !reflect.DeepEqual(gs.Collector, withoutTelemetry.Collector) ||
					gs.PuckCarrier.ID != withoutTelemetry.PuckCarrier.ID ||
					gs.PuckLocation != withoutTelemetry.PuckLocation || gs.Momentum != withoutTelemetry.Momentum {
					t.Fatal("enabling telemetry changed counter-attack resolution")
				}
			}
			if !seenCounter || !seenNoCounter {
				t.Fatalf("did not exercise both counter outcomes: success=%t failure=%t", seenCounter, seenNoCounter)
			}
		})
	}
}

func TestShotTelemetryMissed(t *testing.T) {
	t.Setenv("GODEBUG", "randseednop=0")
	rand.Seed(2)
	gs := shotTelemetryFixture(true)
	gs.PuckCarrier.CloseShotAccMod = 0
	gs.HomeStrategy.Forwards[0].Players = []*GamePlayer{gs.PuckCarrier}
	HandleShot(&gs, true)
	if len(gs.ShotTelemetry.Shots) != 1 {
		t.Fatalf("got %d telemetry rows, want 1", len(gs.ShotTelemetry.Shots))
	}
	shot := gs.ShotTelemetry.Shots[0]
	assertShotContextReset(t, &gs)
	if shot.Outcome != "missed" || shot.ShotQualityChecked || shot.Momentum != initialMomentum+0.85 || shot.PlayNumber == 0 {
		t.Fatalf("incorrect missed-shot telemetry: %+v", shot)
	}
	play := gs.Collector.PlayByPlays[shot.PlayNumber-1]
	if play.Outcome != InAccurateShotID && play.Outcome != PuckScrambleID {
		t.Fatalf("missed shot linked to the wrong play: %+v", play)
	}
}

func TestMissedShotCounters(t *testing.T) {
	t.Setenv("GODEBUG", "randseednop=0")
	for _, tc := range []struct {
		name, zone, destination string
		homeShooter             bool
	}{
		{"home-close", AwayGoal, AwayZone, true},
		{"away-close", HomeGoal, HomeZone, false},
		{"home-long", AwayZone, NeutralZone, true},
		{"away-long", HomeZone, NeutralZone, false},
	} {
		for _, passed := range []bool{false, true} {
			t.Run(tc.name+map[bool]string{false: "-zero-pass", true: "-after-pass"}[passed], func(t *testing.T) {
				newGame := func(enabled bool) GameState {
					gs := shotTelemetryFixture(enabled)
					gs.PuckLocation = tc.zone
					gs.ConsecutivePasses = 0
					if passed {
						gs.ConsecutivePasses = 1
					}
					shooterTeam, defenderTeam := uint16(1), uint16(2)
					if !tc.homeShooter {
						shooterTeam, defenderTeam = 2, 1
					}
					shooter := &GamePlayer{
						ID: 11, BasePlayer: structs.BasePlayer{TeamID: shooterTeam},
						CloseShotAccMod: -0.999999, LongShotAccMod: -0.999999,
						AgilityMod: 1, StrengthMod: 1,
					}
					defender := &GamePlayer{
						ID: 22, BasePlayer: structs.BasePlayer{TeamID: defenderTeam, InjuryRating: 255},
						ShotblockingMod: -0.99, AgilityMod: 1, StrengthMod: 1, PassMod: 1.5,
					}
					gs.PuckCarrier = shooter
					gs.PossessingTeam = uint(shooterTeam)
					gs.zeroPassShotStreaks = map[uint16]uint{shooterTeam: 4}
					gs.HomeStrategy.Goalies = []LineStrategy{{Players: []*GamePlayer{{
						ID: 41, BasePlayer: structs.BasePlayer{TeamID: 1},
					}}}}
					shootingPlaybook, defendingPlaybook := &gs.HomeStrategy, &gs.AwayStrategy
					if !tc.homeShooter {
						shootingPlaybook, defendingPlaybook = &gs.AwayStrategy, &gs.HomeStrategy
					}
					shootingPlaybook.Forwards[0].Players = []*GamePlayer{shooter}
					defendingPlaybook.Forwards[0].Players = []*GamePlayer{defender}
					shootingPlaybook.Gameplan.OffensiveSystem = uint8(structs.OffensiveCrashNet)
					shootingPlaybook.Gameplan.OffensiveIntensity = 10
					return gs
				}

				seen := map[string]bool{}
				for seed := int64(1); seed <= 1500; seed++ {
					gs := newGame(true)
					offense, defense := getPossessionZoneModifiers(&gs)
					pressure := turnoverPressure(offense, defense)
					rand.Seed(seed)
					HandleShot(&gs, tc.zone == HomeGoal || tc.zone == AwayGoal)
					shot := gs.ShotTelemetry.Shots[0]
					if shot.Outcome != "missed" {
						continue
					}
					if shot.PlayNumber == 0 || shot.PlayNumber != len(gs.Collector.PlayByPlays) {
						t.Fatalf("missed shot missing play link: %+v", shot)
					}
					play := gs.Collector.PlayByPlays[shot.PlayNumber-1]
					battle := play.Outcome == PuckScrambleID
					if !battle && play.Outcome != InAccurateShotID {
						t.Fatalf("unexpected missed-shot play: %+v", play)
					}
					defensiveRecovery := gs.PuckCarrier.TeamID != uint16(shot.TeamID)
					key := "normal"
					if battle {
						key = "battle"
						if len(gs.Collector.PlayByPlays) < 2 || gs.Collector.PlayByPlays[shot.PlayNumber-2].EventID != PuckBattleID {
							t.Fatalf("battle play missing before shot: %+v", gs.Collector.PlayByPlays)
						}
					}
					if !defensiveRecovery {
						key += "-attack"
					} else if passed {
						key += "-defense"
					} else if shot.CounterAttack {
						key += "-success"
					} else {
						key += "-failure"
					}
					seen[key] = true
					if shot.CounterAttackChecked != (!passed && defensiveRecovery) {
						t.Fatalf("incorrect eligibility: %+v recovery=%+v", shot, gs.PuckCarrier)
					}
					if shot.CounterAttackChecked {
						wantChance := 13.5
						if tc.zone == HomeGoal || tc.zone == AwayGoal {
							wantChance = 14.5
						}
						if shot.CounterAttackChance != wantChance {
							t.Fatalf("incorrect pre-recovery chance: got %v want %v pressure %d", shot.CounterAttackChance, wantChance, pressure)
						}
					}
					wantZone, wantMomentum, wantZoneID := tc.zone, initialMomentum, uint8(0)
					if shot.CounterAttack {
						wantZone, wantMomentum = tc.destination, initialMomentum+0.75
						_, wantZoneID = getZoneID(wantZone, gs.HomeTeamID, gs.AwayTeamID)
					}
					if gs.PuckLocation != wantZone || gs.Momentum != wantMomentum ||
						play.NextZoneID != wantZoneID || gs.ConsecutivePasses != 0 || gs.AssistingPlayer.ID != 0 {
						t.Fatalf("incorrect state after miss: shot=%+v play=%+v zone=%s momentum=%v", shot, play, gs.PuckLocation, gs.Momentum)
					}
					if shot.CounterAttack && shot.CounterAttackNextZone != wantZone ||
						!shot.CounterAttack && shot.CounterAttackNextZone != "" {
						t.Fatalf("incorrect telemetry destination: %+v", shot)
					}
					rand.Seed(seed)
					withoutTelemetry := newGame(false)
					HandleShot(&withoutTelemetry, tc.zone == HomeGoal || tc.zone == AwayGoal)
					if !reflect.DeepEqual(gs.Collector, withoutTelemetry.Collector) ||
						gs.PuckCarrier.ID != withoutTelemetry.PuckCarrier.ID ||
						gs.PuckLocation != withoutTelemetry.PuckLocation || gs.Momentum != withoutTelemetry.Momentum {
						t.Fatal("enabling telemetry changed missed-shot resolution")
					}
					if seen["normal-attack"] && seen["battle-attack"] &&
						((passed && seen["normal-defense"] && seen["battle-defense"]) ||
							(!passed && seen["normal-success"] && seen["normal-failure"] && seen["battle-success"] && seen["battle-failure"])) {
						return
					}
				}
				t.Fatalf("did not exercise all recovery outcomes: %v", seen)
			})
		}
	}
}

func TestMissedShotUnresolvedRecoveryDoesNotCounter(t *testing.T) {
	t.Setenv("GODEBUG", "randseednop=0")
	gs := shotTelemetryFixture(true)
	gs.ConsecutivePasses = 0
	gs.PuckCarrier.CloseShotAccMod = -0.999999
	rand.Seed(2)
	HandleShot(&gs, true)
	shot := gs.ShotTelemetry.Shots[0]
	if shot.Outcome != "missed" || shot.CounterAttackChecked || shot.PlayNumber != 0 ||
		gs.PuckCarrier.ID != 11 || gs.PuckLocation != AwayGoal || gs.Momentum != initialMomentum {
		t.Fatalf("unresolved rebound produced a counter: shot=%+v state=%+v", shot, gs)
	}
}

func TestRegularShotAccuracyCalibration(t *testing.T) {
	t.Setenv("GODEBUG", "randseednop=0")
	for _, accuracy := range []float64{0, 1.3, 5} {
		for seed := int64(1); seed <= 256; seed++ {
			roll := 1 + 19*rand.New(rand.NewSource(seed)).Float64()
			want := roll+1.7*math.Log(accuracy+1) > 8
			for _, closeShot := range []bool{false, true} {
				rand.Seed(seed)
				if got := CalculateAccuracy(accuracy, closeShot); got != want {
					t.Fatalf("seed %d accuracy %v close=%t: got %t, want %t",
						seed, accuracy, closeShot, got, want)
				}
			}
		}
	}
}

func TestShootoutAccuracyRemainsUnchanged(t *testing.T) {
	t.Setenv("GODEBUG", "randseednop=0")
	for seed := int64(1); seed <= 128; seed++ {
		gs := shotTelemetryFixture(true)
		gs.PuckCarrier.CloseShotAccMod = 0
		roll := 1 + 19*rand.New(rand.NewSource(seed)).Float64()
		rand.Seed(seed)
		HandleShootoutAttempt(&gs)
		shot := gs.ShotTelemetry.Shots[0]
		if got, want := shot.Outcome == "missed", roll <= 14; got != want {
			t.Fatalf("seed %d roll %v: outcome = %s, want missed=%t", seed, roll, shot.Outcome, want)
		}
	}
}

func TestShotSkillAndFlatBonuses(t *testing.T) {
	t.Setenv("GODEBUG", "randseednop=0")
	for _, tc := range []struct {
		name                    string
		power, goalie, bonus    float64
		expectedThresholdChange float64
	}{
		{"equal skill", 7, 7, 0, 0},
		{"power play", 7, 7, 0.85, 0.85},
		{"penalty kill", 7, 7, -0.75, -0.75},
		{"better shooter", 8, 7, 0, 0.25},
		{"better goalie", 7, 8, 0, -0.25},
	} {
		t.Run(tc.name, func(t *testing.T) {
			threshold := CollegeBaseShot + calculateModifier(2*tc.goalie, ScaleFactor) -
				calculateModifier(tc.power, ScaleFactor) - tc.expectedThresholdChange
			goals, saves := 0, 0
			for seed := int64(1); seed <= 1024; seed++ {
				roll := 1 + 19*rand.New(rand.NewSource(seed)).Float64()
				rand.Seed(seed)
				got := CalculateShot(tc.power, tc.bonus, tc.goalie, tc.goalie, CollegeBaseShot)
				if got != (roll > threshold) {
					t.Fatalf("seed %d roll %v: goal = %t, threshold %v", seed, roll, got, threshold)
				}
				if got {
					goals++
				} else {
					saves++
				}
			}
			if goals == 0 || saves == 0 {
				t.Fatalf("expected goals and saves, got %d goals and %d saves", goals, saves)
			}
		})
	}
}

func TestMissedShotFavorsDefensiveRecovery(t *testing.T) {
	t.Setenv("GODEBUG", "randseednop=0")
	for _, homeShooter := range []bool{true, false} {
		t.Run(fmt.Sprintf("home-shooter=%t", homeShooter), func(t *testing.T) {
			newGame := func() GameState {
				gs := shotTelemetryFixture(false)
				shooterTeam, defenderTeam := uint16(1), uint16(2)
				if !homeShooter {
					shooterTeam, defenderTeam = 2, 1
					gs.PuckLocation = HomeGoal
				}
				shooter := &GamePlayer{ID: 11, BasePlayer: structs.BasePlayer{TeamID: shooterTeam}, AgilityMod: 1, StrengthMod: 1}
				defender := &GamePlayer{ID: 22, BasePlayer: structs.BasePlayer{TeamID: defenderTeam}, AgilityMod: 1, StrengthMod: 1}
				gs.PuckCarrier, gs.PossessingTeam = shooter, uint(shooterTeam)
				shootingPlaybook, defendingPlaybook := &gs.HomeStrategy, &gs.AwayStrategy
				if !homeShooter {
					shootingPlaybook, defendingPlaybook = &gs.AwayStrategy, &gs.HomeStrategy
				}
				shootingPlaybook.Forwards[0].Players = []*GamePlayer{shooter}
				defendingPlaybook.Forwards[0].Players = []*GamePlayer{defender}
				return gs
			}

			type counts struct{ total, baselineDefense, missedDefense int }
			results := map[bool]*counts{false: {}, true: {}}
			for seed := int64(1); seed <= 3000; seed++ {
				baseline, missed := newGame(), newGame()
				rand.Seed(seed)
				basePlayer := HandleReboundAfterShot(&baseline, SlapshotCheckID, GoalieSaveID, 11, 21)
				rand.Seed(seed)
				missPlayer := HandleReboundAfterShot(&missed, SlapshotCheckID, InAccurateShotID, 11, 21)
				if basePlayer == nil || missPlayer == nil {
					t.Fatal("rebound recovery was unresolved")
				}
				battle := missed.Collector.PlayByPlays[len(missed.Collector.PlayByPlays)-1].Outcome == PuckScrambleID
				c := results[battle]
				c.total++
				shooterTeam := uint16(1)
				if !homeShooter {
					shooterTeam = 2
				}
				if basePlayer.TeamID != shooterTeam {
					c.baselineDefense++
				}
				if missPlayer.TeamID != shooterTeam {
					c.missedDefense++
				}
			}
			for battle, c := range results {
				if c.total < 100 || float64(c.missedDefense-c.baselineDefense)/float64(c.total) < 0.06 {
					t.Errorf("battle=%t: insufficient defensive recovery increase: %+v", battle, c)
				}
			}
		})
	}
}

func TestPowerPlayAndShorthandedShotBonuses(t *testing.T) {
	t.Setenv("GODEBUG", "randseednop=0")
	goals := [3]int{}
	for seed := int64(1); seed <= 1024; seed++ {
		for i, powerPlayTeam := range []uint{0, 1, 2} {
			gs := shotTelemetryFixture(true)
			gs.IsPowerPlay, gs.PowerPlayTeamID = powerPlayTeam != 0, powerPlayTeam
			gs.Momentum, gs.ConsecutivePasses = initialMomentum, 0
			gs.PuckCarrier.CloseShotPowerMod = 7
			goalie := gs.AwayStrategy.Goalies[0].Players[0]
			goalie.GoalkeepingMod, goalie.StrengthMod, goalie.InjuryRating = 7, 7, 255
			gs.AwayStrategy.Forwards[0].Players = []*GamePlayer{{
				ID: 22, BasePlayer: structs.BasePlayer{TeamID: 2, InjuryRating: 255},
				ShotblockingMod: -0.99,
			}}
			rand.Seed(seed)
			HandleShot(&gs, true)
			shot := gs.ShotTelemetry.Shots[0]
			wantBonus := []float64{0, 0.85, -0.75}[i]
			if !shot.ShotQualityChecked || shot.ShotBonus != wantBonus {
				t.Fatalf("seed %d power-play team %d: unexpected shot telemetry %+v", seed, powerPlayTeam, shot)
			}
			if shot.Outcome == "goal" {
				goals[i]++
			}
		}
	}
	if goals[1]-goals[0] < 25 || goals[0]-goals[2] < 25 {
		t.Fatalf("power play and shorthanded scoring effects too small: %v", goals)
	}
}

func TestRegularShotScoringThresholds(t *testing.T) {
	t.Setenv("GODEBUG", "randseednop=0")
	for _, tc := range []struct {
		name              string
		college, overtime bool
		threshold         float64
	}{
		{"college", true, false, CollegeBaseShot},
		{"pro", false, false, ProBaseShot},
		{"college-overtime", true, true, CollegeBaseShot - 0.75},
		{"pro-overtime", false, true, ProBaseShot - 0.75},
	} {
		t.Run(tc.name, func(t *testing.T) {
			goals, saves := 0, 0
			for seed := int64(1); seed <= 256; seed++ {
				gs := shotTelemetryFixture(true)
				gs.IsCollegeGame, gs.IsOvertime = tc.college, tc.overtime
				gs.ConsecutivePasses = 0
				gs.Momentum = initialMomentum
				gs.PuckCarrier.CloseShotPowerMod = 0
				gs.PuckCarrier.OneTimerMod = 0
				gs.AwayStrategy.Goalies[0].Players[0].InjuryRating = 255
				gs.AwayStrategy.Forwards[0].Players = []*GamePlayer{{
					ID: 22, BasePlayer: structs.BasePlayer{TeamID: 2, InjuryRating: 255},
					ShotblockingMod: -0.99,
				}}
				r := rand.New(rand.NewSource(seed))
				r.Intn(4)
				r.Float64()
				r.Float64()
				r.Float64()
				roll := 1 + 19*r.Float64()
				rand.Seed(seed)
				HandleShot(&gs, true)
				shot := gs.ShotTelemetry.Shots[0]
				want := "saved"
				if roll > tc.threshold {
					want = "goal"
					goals++
				} else {
					saves++
				}
				if shot.Outcome != want {
					t.Fatalf("seed %d roll %v: outcome = %s, want %s", seed, roll, shot.Outcome, want)
				}
			}
			if goals == 0 || saves == 0 {
				t.Fatalf("did not exercise goals and saves: goals=%d saves=%d", goals, saves)
			}
		})
	}
}

func TestShotTelemetrySaved(t *testing.T) {
	t.Setenv("GODEBUG", "randseednop=0")
	rand.Seed(1)
	gs := shotTelemetryFixture(true)
	gs.AwayStrategy.Forwards[0].Players = []*GamePlayer{{
		ID: 22, BasePlayer: structs.BasePlayer{TeamID: 2, InjuryRating: 255},
		ShotblockingMod: -0.99,
	}}
	gs.AwayStrategy.Goalies[0].Players[0].StrengthMod = 1e12
	HandleShot(&gs, true)
	if len(gs.ShotTelemetry.Shots) != 1 {
		t.Fatalf("got %d telemetry rows, want 1", len(gs.ShotTelemetry.Shots))
	}
	shot := gs.ShotTelemetry.Shots[0]
	assertShotContextReset(t, &gs)
	if shot.Outcome != "saved" || !shot.ShotQualityChecked || math.Abs(shot.ShotBonus-0.3825) > 1e-12 ||
		shot.AssistingPlayerID != 0 || shot.PlayNumber == 0 {
		t.Fatalf("incorrect saved-shot telemetry: %+v", shot)
	}
	if gs.Collector.PlayByPlays[shot.PlayNumber-1].Outcome != GoalieSaveID {
		t.Fatal("saved shot linked to the wrong play")
	}
}

func TestGoalieSaveCounterPreference(t *testing.T) {
	t.Setenv("GODEBUG", "randseednop=0")
	for _, homeGoalie := range []bool{false, true} {
		for _, preference := range []uint8{0, 50, 100} {
			name := fmt.Sprintf("home=%t/preference=%d", homeGoalie, preference)
			t.Run(name, func(t *testing.T) {
				shooterTeam, goalieTeam := uint16(1), uint16(2)
				if homeGoalie {
					shooterTeam, goalieTeam = 2, 1
				}
				newGame := func(telemetry bool) GameState {
					gs := shotTelemetryFixture(telemetry)
					gs.ConsecutivePasses = 0
					if homeGoalie {
						gs.PuckLocation = HomeGoal
					}
					shooter := &GamePlayer{ID: 11, BasePlayer: structs.BasePlayer{TeamID: shooterTeam, Position: "C", InjuryRating: 255},
						CloseShotAccMod: 1e9, CloseShotPowerMod: 1e9, AgilityMod: 1, StrengthMod: 1}
					goalie := &GamePlayer{ID: 21, BasePlayer: structs.BasePlayer{TeamID: goalieTeam, Position: Goalie, InjuryRating: 255},
						StrengthMod: 1e12, GoalieVisionMod: 2, PassMod: 1}
					center := &GamePlayer{ID: 22, BasePlayer: structs.BasePlayer{TeamID: goalieTeam, Position: "C", InjuryRating: 255},
						ShotblockingMod: -0.99, AgilityMod: 1, StrengthMod: 1}
					winger := &GamePlayer{ID: 23, BasePlayer: structs.BasePlayer{TeamID: goalieTeam, Position: "F", InjuryRating: 255},
						ShotblockingMod: -0.99, AgilityMod: 1, StrengthMod: 1}
					shooterWing := &GamePlayer{ID: 12, BasePlayer: structs.BasePlayer{TeamID: shooterTeam, Position: "F", InjuryRating: 255},
						AgilityMod: 1, StrengthMod: 1}
					shooting, defending := &gs.HomeStrategy, &gs.AwayStrategy
					if homeGoalie {
						shooting, defending = &gs.AwayStrategy, &gs.HomeStrategy
					}
					shooting.Forwards[0].Players = []*GamePlayer{shooter, shooterWing}
					defending.Forwards[0].Players = []*GamePlayer{center, winger}
					defending.Goalies = []LineStrategy{
						{Players: []*GamePlayer{{ID: 99, BasePlayer: structs.BasePlayer{TeamID: goalieTeam, Position: Goalie}}}},
						{Players: []*GamePlayer{goalie}, GoalieCounterPreference: preference},
					}
					defending.CurrentGoalie = 1
					gs.PuckCarrier = shooter
					gs.PossessingTeam = uint(shooterTeam)
					gs.zeroPassShotStreaks = map[uint16]uint{goalieTeam: 4}
					return gs
				}
				seenCover, seenCounter, seenFailure := false, false, false
				for seed := int64(1); seed <= 400; seed++ {
					rand.Seed(seed)
					gs := newGame(true)
					HandleShot(&gs, true)
					if len(gs.ShotTelemetry.Shots) != 1 || gs.ShotTelemetry.Shots[0].Outcome != "saved" {
						continue
					}
					if gs.pendingGoalieDecision == nil || gs.pendingGoalieDecision.goalieID != 21 {
						t.Fatal("save did not schedule the active goalie's decision")
					}
					expectCounterDecision := preference == 100
					if preference > 0 && preference < 100 {
						expectCounterDecision = rand.Float64()*100 < float64(preference)
						rand.Seed(seed)
						gs = newGame(true)
						HandleShot(&gs, true)
					}
					HandleBaseEvents(&gs)
					shot := gs.ShotTelemetry.Shots[0]
					if (shot.GoalieDecision == "counter") != expectCounterDecision {
						t.Fatalf("preference %d did not use the expected percentage roll: %+v", preference, shot)
					}
					if gs.pendingGoalieDecision != nil {
						t.Fatal("goalie decision was not consumed")
					}
					switch shot.GoalieDecision {
					case "cover":
						seenCover = true
						if preference == 100 || shot.GoalieCounterChecked ||
							gs.Collector.PlayByPlays[shot.PlayNumber].Outcome != GoalieHoldID {
							t.Fatalf("incorrect cover: %+v", shot)
						}
					case "counter":
						if preference == 0 || !shot.GoalieCounterChecked || shot.GoalieCounterChance != 26 {
							t.Fatalf("incorrect counter check: %+v", shot)
						}
						if shot.GoalieCounter {
							seenCounter = true
							wantZone := AwayZone
							if homeGoalie {
								wantZone = HomeZone
							}
							_, zoneID := getZoneID(wantZone, gs.HomeTeamID, gs.AwayTeamID)
							play := gs.Collector.PlayByPlays[shot.PlayNumber]
							if shot.GoalieCounterNextZone != wantZone || gs.PuckLocation != wantZone ||
								play.EventID != LongPassCheckID || play.Outcome != ReceivedPassID || play.NextZoneID != zoneID ||
								gs.PuckCarrier.TeamID != goalieTeam || gs.Momentum < initialMomentum+0.75 ||
								gs.ConsecutivePasses != 1 || gs.AssistingPlayer.ID != 21 || gs.zeroPassShotStreaks[goalieTeam] != 0 {
								t.Fatalf("incorrect successful goalie counter: shot=%+v play=%+v", shot, play)
							}
						} else {
							seenFailure = true
							play := gs.Collector.PlayByPlays[shot.PlayNumber]
							if shot.GoalieCounterNextZone != "" || play.EventID != PassCheckID {
								t.Fatalf("failed counter did not fall back to a normal pass: shot=%+v play=%+v", shot, play)
							}
						}
					default:
						t.Fatalf("missing goalie decision: %+v", shot)
					}
					rand.Seed(seed)
					withoutTelemetry := newGame(false)
					HandleShot(&withoutTelemetry, true)
					HandleBaseEvents(&withoutTelemetry)
					if !reflect.DeepEqual(gs.Collector, withoutTelemetry.Collector) ||
						gs.PuckCarrier.ID != withoutTelemetry.PuckCarrier.ID ||
						gs.PuckLocation != withoutTelemetry.PuckLocation || gs.Momentum != withoutTelemetry.Momentum {
						t.Fatal("telemetry changed goalie decision")
					}
					if (preference == 0 && seenCover) ||
						(preference == 50 && seenCover && seenCounter && seenFailure) ||
						(preference == 100 && seenCounter && seenFailure) {
						return
					}
				}
				t.Fatalf("missing expected outcomes: cover=%t counter=%t failure=%t", seenCover, seenCounter, seenFailure)
			})
		}
	}
}

func TestGoalieCounterChanceBounds(t *testing.T) {
	for _, tc := range []struct {
		vision, pass, want float64
	}{
		{2, 1, 26}, {-20, 0, 0}, {50, 0, 60},
	} {
		goalie := &GamePlayer{GoalieVisionMod: tc.vision, PassMod: tc.pass}
		if got := goalieCounterChance(goalie); got != tc.want {
			t.Fatalf("vision %v pass %v: got %v, want %v", tc.vision, tc.pass, got, tc.want)
		}
	}
}

func TestGoaliePreferenceLoadedAndClearedOnPossessionChange(t *testing.T) {
	goalie := &GamePlayer{ID: 21, BasePlayer: structs.BasePlayer{TeamID: 2}}
	lines, _ := LoadLineStrategies([]structs.BaseLineup{{
		LineType: 3, LineupPlayerIDs: structs.LineupPlayerIDs{GoalieID: 21},
	}}, map[uint]*GamePlayer{21: goalie})
	if len(lines) != 1 || lines[0].GoalieCounterPreference != 0 {
		t.Fatal("zero preference was not preserved when loading the goalie lineup")
	}
	gs := shotTelemetryFixture(true)
	gs.AwayStrategy.Goalies[0].Players[0].StrengthMod = 1e12
	rand.Seed(1)
	HandleShot(&gs, true)
	if gs.pendingGoalieDecision == nil || gs.pendingGoalieDecision.preference != 0 {
		t.Fatal("an unset goalie preference did not default to covering")
	}
	gs.pendingGoalieDecision = &goalieSaveDecision{goalieID: 21, preference: 100}
	gs.SetPuckBearer(&GamePlayer{ID: 22, BasePlayer: structs.BasePlayer{TeamID: 2}}, false, false)
	if gs.pendingGoalieDecision != nil {
		t.Fatal("goalie decision survived a possession change")
	}
}

func TestShotModifiersPreserveFractionalAttributes(t *testing.T) {
	shooter := &GamePlayer{
		CloseShotAccMod: 0.91, CloseShotPowerMod: 1.27,
		LongShotAccMod: 1.53, LongShotPowerMod: 2.08,
	}
	goalie := &GamePlayer{
		StrengthMod: 0.74, AgilityMod: 1.16,
		GoalkeepingMod: 1.42, GoalieVisionMod: 1.89,
	}

	accuracy, power, goalieMod, goalKeepingMod := getShotModifiers(shooter, goalie, true)
	if accuracy != shooter.CloseShotAccMod || power != shooter.CloseShotPowerMod ||
		goalieMod != goalie.StrengthMod || goalKeepingMod != goalie.GoalkeepingMod {
		t.Fatalf("close-shot modifiers = %v/%v/%v/%v", accuracy, power, goalieMod, goalKeepingMod)
	}

	accuracy, power, goalieMod, goalKeepingMod = getShotModifiers(shooter, goalie, false)
	if accuracy != shooter.LongShotAccMod || power != shooter.LongShotPowerMod ||
		goalieMod != goalie.AgilityMod || goalKeepingMod != goalie.GoalieVisionMod {
		t.Fatalf("long-shot modifiers = %v/%v/%v/%v", accuracy, power, goalieMod, goalKeepingMod)
	}
}

func TestHandleShotSavedWithoutBlockingDefender(t *testing.T) {
	gs := shotTelemetryFixture(true)
	gs.AwayStrategy.Forwards[0].Players = nil
	gs.AwayStrategy.Defenders[0].Players = nil
	gs.PuckCarrier.CloseShotAccMod = 1e9
	gs.PuckCarrier.CloseShotPowerMod = 1e9
	goalie := gs.AwayStrategy.Goalies[0].Players[0]
	goalie.StrengthMod = 1e12
	goalie.GoalkeepingMod = 1e12

	HandleShot(&gs, true)

	if len(gs.ShotTelemetry.Shots) != 1 || gs.ShotTelemetry.Shots[0].Outcome != "saved" {
		t.Fatalf("shot without a blocking defender was not saved: %+v", gs.ShotTelemetry.Shots)
	}
}

func TestHandleShotUsesGoalieInjuryState(t *testing.T) {
	gs := shotTelemetryFixture(true)
	shooter := gs.PuckCarrier
	shooter.Position = "C"
	homeWinger := &GamePlayer{ID: 12, BasePlayer: structs.BasePlayer{TeamID: 1}}
	awayCenter := &GamePlayer{
		ID: 22, BasePlayer: structs.BasePlayer{TeamID: 2, Position: "C"},
		ShotblockingMod: -0.99,
	}
	awayWinger := &GamePlayer{ID: 23, BasePlayer: structs.BasePlayer{TeamID: 2}, ShotblockingMod: -0.99}
	gs.HomeStrategy.Forwards[0].Players = []*GamePlayer{shooter, homeWinger}
	gs.AwayStrategy.Forwards[0].Players = []*GamePlayer{awayCenter, awayWinger}
	goalie := gs.AwayStrategy.Goalies[0].Players[0]
	goalie.IsInjured = true
	goalie.StrengthMod = 1e12
	goalie.GoalkeepingMod = 1e12

	HandleShot(&gs, true)

	if gs.PuckCarrier == goalie {
		t.Fatal("an injured goalie kept the puck after a save instead of stopping play")
	}
}
