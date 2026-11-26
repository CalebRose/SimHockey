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

func TestShotTelemetryShootoutAndOptOut(t *testing.T) {
	gs := shotTelemetryFixture(true)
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
