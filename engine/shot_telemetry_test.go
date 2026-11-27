package engine

import (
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
				gs.PuckCarrier.CloseShotAccMod = 0
				gs.HomeStrategy.Forwards[0].Players = []*GamePlayer{gs.PuckCarrier}
			case "saved":
				gs.AwayStrategy.Forwards[0].Players = []*GamePlayer{{
					ID: 22, BasePlayer: structs.BasePlayer{TeamID: 2, InjuryRating: 255}, ShotblockingMod: -0.99,
				}}
				gs.AwayStrategy.Goalies[0].Players[0].StrengthMod = 1e9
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
	rand.Seed(1)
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

func TestShotTelemetrySaved(t *testing.T) {
	t.Setenv("GODEBUG", "randseednop=0")
	rand.Seed(1)
	gs := shotTelemetryFixture(true)
	gs.AwayStrategy.Forwards[0].Players = []*GamePlayer{{
		ID: 22, BasePlayer: structs.BasePlayer{TeamID: 2, InjuryRating: 255},
		ShotblockingMod: -0.99,
	}}
	gs.AwayStrategy.Goalies[0].Players[0].StrengthMod = 1e9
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
