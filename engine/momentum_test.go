package engine

import (
	"math"
	"testing"

	"github.com/CalebRose/SimHockey/structs"
)

func TestMomentumBonusByPassingSkill(t *testing.T) {
	const samples = 1000
	for _, passMod := range []float64{0.5, 0.85, 1, 5, 8} {
		player := &GamePlayer{PassMod: passMod}
		gs := GameState{PuckCarrier: player}
		minBonus, maxBonus, total := math.Inf(1), math.Inf(-1), 0.0
		expectedMin, expectedMax := math.Min(0.17, passMod/5), math.Max(0.17, passMod/5)
		for i := 0; i < samples; i++ {
			bonus := gs.GetMomentumBonus()
			if bonus < expectedMin || bonus > expectedMax {
				t.Fatalf("PassMod %.1f: bonus %.4f outside [%.4f, %.4f]", passMod, bonus, expectedMin, expectedMax)
			}
			minBonus = math.Min(minBonus, bonus)
			maxBonus = math.Max(maxBonus, bonus)
			total += bonus
		}
		t.Logf("PassMod %.1f: bonus range %.3f..%.3f, sample mean %.3f (%d samples)", passMod, minBonus, maxBonus, total/samples, samples)
	}
}

func TestMomentumPossessionChanges(t *testing.T) {
	first := &GamePlayer{ID: 1, BasePlayer: structs.BasePlayer{TeamID: 1}, PassMod: 1}
	teammate := &GamePlayer{ID: 2, BasePlayer: structs.BasePlayer{TeamID: 1}, PassMod: 1}
	opponent := &GamePlayer{ID: 3, BasePlayer: structs.BasePlayer{TeamID: 2}, PassMod: 1}
	gs := GameState{PuckCarrier: first}
	gs.ResetMomentum()
	baseline := gs.Momentum

	gs.SetPuckBearer(teammate, false, true)
	regularGain := gs.Momentum - baseline
	if regularGain <= 0 {
		t.Fatalf("same-team pass did not increase momentum: %.3f -> %.3f", baseline, gs.Momentum)
	}
	gs.ResetMomentum()
	gs.SetPuckBearer(first, true, true)
	longGain := gs.Momentum - baseline
	if longGain <= regularGain {
		t.Fatalf("long/back pass gain %.3f is not greater than regular pass gain %.3f", longGain, regularGain)
	}

	beforeBreakaway := gs.Momentum
	gs.TriggerBreakaway()
	if gs.Momentum <= beforeBreakaway {
		t.Fatalf("breakaway did not increase momentum: %.3f -> %.3f", beforeBreakaway, gs.Momentum)
	}
	breakawayGain := gs.Momentum - beforeBreakaway
	gs.SetPuckBearer(opponent, false, false)
	if gs.Momentum != baseline {
		t.Fatalf("turnover did not reset momentum: got %.3f, want %.3f", gs.Momentum, baseline)
	}
	t.Logf("reset %.3f; regular pass +%.3f; long/back pass +%.3f; breakaway +%.3f",
		baseline, regularGain, longGain, breakawayGain)
}

func TestPassingSystemMomentumBonus(t *testing.T) {
	for _, tc := range []struct {
		name      string
		system    structs.OffensiveSystemType
		intensity uint8
		home      bool
		longPass  bool
		wantBonus float64
	}{
		{"home cycle medium", structs.OffensiveCycleGame, 5, true, false, 0.03},
		{"away umbrella low", structs.OffensiveUmbrella, 1, false, false, 0.006},
		{"home east-west high", structs.OffensiveEastWestMotion, 10, true, false, 0.06},
		{"away cycle long pass", structs.OffensiveCycleGame, 5, false, true, 0.08},
		{"zero intensity", structs.OffensiveUmbrella, 0, true, false, 0},
		{"other system", structs.OffensiveQuickTransition, 10, false, false, 0},
		{"unknown system", 0, 5, true, false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			teamID := uint16(1)
			if !tc.home {
				teamID = 2
			}
			passer := &GamePlayer{ID: 1, BasePlayer: structs.BasePlayer{TeamID: teamID}, PassMod: 0.85}
			receiver := &GamePlayer{ID: 2, BasePlayer: structs.BasePlayer{TeamID: teamID}}
			plan := structs.BaseGameplan{OffensiveSystem: uint8(tc.system), OffensiveIntensity: tc.intensity}
			otherPlan := structs.BaseGameplan{OffensiveSystem: uint8(structs.OffensiveUmbrella), OffensiveIntensity: 10}
			gs := GameState{
				HomeTeamID: 1, AwayTeamID: 2, PuckCarrier: passer, Momentum: initialMomentum,
				zeroPassShotStreaks: map[uint16]uint{teamID: 3},
				HomeStrategy:        GamePlaybook{Gameplan: otherPlan},
				AwayStrategy:        GamePlaybook{Gameplan: otherPlan},
			}
			if tc.home {
				gs.HomeStrategy.Gameplan = plan
			} else {
				gs.AwayStrategy.Gameplan = plan
			}
			gs.SetPuckBearer(receiver, tc.longPass, true)
			want := initialMomentum + 0.17 + tc.wantBonus
			if math.Abs(gs.Momentum-want) > 1e-12 {
				t.Fatalf("momentum = %v, want %v", gs.Momentum, want)
			}
			if gs.PuckCarrier != receiver || gs.AssistingPlayer != passer ||
				gs.ConsecutivePasses != 1 || gs.zeroPassShotStreaks[teamID] != 0 {
				t.Fatal("completed pass did not preserve possession, assist, or streak behavior")
			}
		})
	}
}

func TestPassingSystemBonusRequiresCompletedPass(t *testing.T) {
	passer := &GamePlayer{ID: 1, BasePlayer: structs.BasePlayer{TeamID: 1}, PassMod: 1}
	teammate := &GamePlayer{ID: 2, BasePlayer: structs.BasePlayer{TeamID: 1}}
	opponent := &GamePlayer{ID: 3, BasePlayer: structs.BasePlayer{TeamID: 2}}
	gs := GameState{
		HomeTeamID: 1, AwayTeamID: 2, PuckCarrier: passer, Momentum: initialMomentum,
		HomeStrategy: GamePlaybook{Gameplan: structs.BaseGameplan{
			OffensiveSystem: uint8(structs.OffensiveCycleGame), OffensiveIntensity: 10,
		}},
	}
	gs.SetPuckBearer(passer, false, true)
	if gs.Momentum != initialMomentum {
		t.Fatal("same-player possession gained pass momentum")
	}
	gs.SetPuckBearer(teammate, false, false)
	if gs.Momentum != initialMomentum {
		t.Fatal("non-pass possession gained pass momentum")
	}
	gs.SetPuckBearer(opponent, false, true)
	if gs.Momentum != initialMomentum || gs.ConsecutivePasses != 0 {
		t.Fatal("turnover gained pass momentum")
	}
}

func TestPassingSystemBonusFeedsShotTelemetry(t *testing.T) {
	gs := shotTelemetryFixture(true)
	gs.HomeStrategy.Gameplan = structs.BaseGameplan{
		OffensiveSystem: uint8(structs.OffensiveUmbrella), OffensiveIntensity: 5,
	}
	gs.PuckCarrier.PassMod = 0.85
	gs.Momentum = initialMomentum
	gs.ConsecutivePasses = 0
	receiver := &GamePlayer{
		ID: 12, BasePlayer: structs.BasePlayer{TeamID: 1},
		OneTimerMod: 2, CloseShotAccMod: 1e9, CloseShotPowerMod: 1e9,
	}
	gs.SetPuckBearer(receiver, false, true)
	HandleShot(&gs, true)
	shot := gs.ShotTelemetry.Shots[0]
	if !shot.ShotQualityChecked || math.Abs(shot.Momentum-(initialMomentum+0.20)) > 1e-12 ||
		math.Abs(shot.ShotBonus-0.30) > 1e-12 || shot.ConsecutivePasses != 1 {
		t.Fatalf("shot did not capture passing-system momentum: %+v", shot)
	}
}

func TestAgilityDefenseBypass(t *testing.T) {
	for _, tc := range []struct {
		name              string
		roll              int
		agility, momentum float64
		wantBypass        bool
	}{
		{"low momentum", 7, 1, -1, false},
		{"higher momentum", 7, 1, 1, true},
		{"low agility", 7, 0, 0, false},
		{"higher agility", 7, 2, 0, true},
		{"threshold is exclusive", 7, 1, 0, false},
		{"critical failure", CritFail, 100, 100, false},
		{"critical success", CritSuccess, -100, -100, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := bypassesAgilityDefense(tc.roll, tc.agility, tc.momentum); got != tc.wantBypass {
				t.Errorf("bypassesAgilityDefense(%d, %v, %v) = %v, want %v",
					tc.roll, tc.agility, tc.momentum, got, tc.wantBypass)
			}
		})
	}
}

func TestPossessionWithoutPassDoesNotAddMomentumOrAssist(t *testing.T) {
	first := &GamePlayer{ID: 1, BasePlayer: structs.BasePlayer{TeamID: 1}, PassMod: 1}
	teammate := &GamePlayer{ID: 2, BasePlayer: structs.BasePlayer{TeamID: 1}}
	opponent := &GamePlayer{ID: 3, BasePlayer: structs.BasePlayer{TeamID: 2}}
	gs := GameState{PuckCarrier: first, Momentum: initialMomentum + 0.4, ConsecutivePasses: 2, AssistingPlayer: teammate}

	gs.SetPuckBearer(first, false, false)
	if gs.Momentum != initialMomentum+0.4 || gs.ConsecutivePasses != 2 || gs.AssistingPlayer != teammate {
		t.Fatal("same-player recovery changed passing context")
	}
	gs.SetPuckBearer(teammate, false, false)
	if gs.Momentum != initialMomentum+0.4 || gs.ConsecutivePasses != 2 || gs.AssistingPlayer.ID != 0 {
		t.Fatal("same-team recovery added momentum or attributed an assist")
	}
	gs.SetPuckBearer(opponent, false, false)
	if gs.Momentum != initialMomentum || gs.ConsecutivePasses != 0 || gs.AssistingPlayer.ID != 0 {
		t.Fatal("turnover did not clear passing context")
	}
	gs.SetPuckBearer(&GamePlayer{}, false, false)
	gs.SetPuckBearer(first, false, false)
	if gs.PuckCarrier != first || gs.Momentum != initialMomentum || gs.AssistingPlayer.ID != 0 {
		t.Fatal("possession after a cleared puck gained momentum or an assist")
	}

	gs.PuckCarrier = nil
	gs.SetPuckBearer(first, false, false)
	if gs.PuckCarrier != first {
		t.Fatal("failed to establish possession from a nil carrier")
	}
}

func TestPassCounterDoesNotOverflow(t *testing.T) {
	first := &GamePlayer{ID: 1, BasePlayer: structs.BasePlayer{TeamID: 1}, PassMod: 1}
	teammate := &GamePlayer{ID: 2, BasePlayer: structs.BasePlayer{TeamID: 1}}
	gs := GameState{PuckCarrier: first, ConsecutivePasses: 255}
	gs.SetPuckBearer(teammate, false, true)
	if gs.ConsecutivePasses != 255 || gs.GetConsecutivePassingBonus() != 4 || gs.AssistingPlayer != first {
		t.Fatal("completed pass did not preserve the saturated counter and assist")
	}
}

func TestFaceoffClearsPassingContext(t *testing.T) {
	homeCenter := &GamePlayer{ID: 1, BasePlayer: structs.BasePlayer{TeamID: 1, Position: "C"}}
	homeSkater := &GamePlayer{ID: 2, BasePlayer: structs.BasePlayer{TeamID: 1, Position: "D"}}
	awayCenter := &GamePlayer{ID: 3, BasePlayer: structs.BasePlayer{TeamID: 2, Position: "C"}}
	awaySkater := &GamePlayer{ID: 4, BasePlayer: structs.BasePlayer{TeamID: 2, Position: "D"}}
	gs := GameState{
		HomeTeamID: 1, AwayTeamID: 2, PuckCarrier: homeCenter,
		Momentum: initialMomentum + 1, ConsecutivePasses: 3, AssistingPlayer: homeSkater,
		HomeStrategy:        GamePlaybook{Forwards: []LineStrategy{{Players: []*GamePlayer{homeCenter}}}, Defenders: []LineStrategy{{Players: []*GamePlayer{homeSkater}}}},
		AwayStrategy:        GamePlaybook{Forwards: []LineStrategy{{Players: []*GamePlayer{awayCenter}}}, Defenders: []LineStrategy{{Players: []*GamePlayer{awaySkater}}}},
		zeroPassShotStreaks: map[uint16]uint{1: 2, 2: 3},
	}
	HandleFaceoff(&gs)
	if gs.PuckCarrier.ID == 0 || gs.Momentum != initialMomentum || gs.ConsecutivePasses != 0 || gs.AssistingPlayer.ID != 0 {
		t.Fatalf("faceoff did not clear passing context: carrier=%d momentum=%v passes=%d assister=%d",
			gs.PuckCarrier.ID, gs.Momentum, gs.ConsecutivePasses, gs.AssistingPlayer.ID)
	}
	if gs.zeroPassShotStreaks[1] != 2 || gs.zeroPassShotStreaks[2] != 3 {
		t.Fatal("faceoff changed team zero-pass shot streaks")
	}
}

func TestOffensiveShotPassGuard(t *testing.T) {
	for _, tc := range []struct {
		name               string
		shot, pass         int
		wantShot, wantPass int
	}{
		{"extreme", 50, 2, 32, 8},
		{"at ratio", 40, 10, 40, 10},
		{"above ratio", 41, 10, 40, 10},
		{"balanced", 20, 15, 20, 15},
		{"nonpositive", -1, -3, 1, 8},
	} {
		t.Run(tc.name, func(t *testing.T) {
			weights := EventWeights{ShotWeight: tc.shot, PassWeight: tc.pass, LongPassWeight: 3, PassBackWeight: 4}
			guardOffensiveShotPassWeights(&weights)
			if weights.ShotWeight != tc.wantShot || weights.PassWeight != tc.wantPass ||
				weights.LongPassWeight != 3 || weights.PassBackWeight != 4 {
				t.Fatalf("guarded weights = %+v, want shot=%d pass=%d", weights, tc.wantShot, tc.wantPass)
			}
		})
	}
}

func TestOffensiveEventWeightsGuardBeforePassBonus(t *testing.T) {
	allocation := structs.Allocations{AGZShot: 25, AGZPass: 1, AZShot: 25, AZPass: 1}
	player := &GamePlayer{ID: 1, BasePlayer: structs.BasePlayer{TeamID: 1, Allocations: allocation}}
	gs := GameState{
		HomeTeamID: 1, AwayTeamID: 2, PuckCarrier: player, Momentum: initialMomentum, ConsecutivePasses: 2,
		HomeStrategy: GamePlaybook{Forwards: []LineStrategy{{Allocations: allocation}}},
		AwayStrategy: GamePlaybook{Defenders: []LineStrategy{{}}},
	}
	for _, zone := range []string{AwayGoal, AwayZone} {
		gs.PuckLocation = zone
		weights := calculateOffensiveEventWeights(&gs)
		if weights.ShotWeight != 32 || weights.PassWeight != 8 {
			t.Errorf("%s: guarded shot/pass = %d/%d, want 32/8", zone, weights.ShotWeight, weights.PassWeight)
		}
		for _, tc := range []struct {
			passes uint8
			want   int
		}{{0, 32}, {1, 42}, {2, 52}, {4, 72}, {5, 72}} {
			gs.ConsecutivePasses = tc.passes
			if got := calculateShotWeight(weights.ShotWeight, gs.GetConsecutivePassingBonus()); got != tc.want {
				t.Errorf("%s: shot weight after %d passes = %d, want %d", zone, tc.passes, got, tc.want)
			}
		}
	}
}

func TestOffensiveGuardUsesSystemAdjustedWeights(t *testing.T) {
	allocation := structs.Allocations{AZShot: 16, AZPass: 4}
	player := &GamePlayer{ID: 1, BasePlayer: structs.BasePlayer{TeamID: 1, Allocations: allocation}}
	gs := GameState{
		HomeTeamID: 1, AwayTeamID: 2, PuckCarrier: player, PuckLocation: AwayZone, Momentum: initialMomentum,
		HomeStrategy: GamePlaybook{
			Forwards: []LineStrategy{{Allocations: allocation}},
			Gameplan: structs.BaseGameplan{OffensiveSystem: uint8(structs.Offensive212Forecheck), OffensiveIntensity: 5},
		},
		AwayStrategy: GamePlaybook{Defenders: []LineStrategy{{}}},
	}
	raw := CalculateEventWeights(&gs)
	if raw.ShotWeight != 31 || raw.PassWeight != 8 {
		t.Fatalf("unexpected raw weights: %+v", raw)
	}
	weights := calculateOffensiveEventWeights(&gs)
	if weights.ShotWeight != 32 || weights.PassWeight != 8 {
		t.Fatalf("system-adjusted weights = %d/%d, want capped 32/8", weights.ShotWeight, weights.PassWeight)
	}
}

func TestTurnoverPressureInEventWeightsAndCounterChance(t *testing.T) {
	player := &GamePlayer{ID: 1, BasePlayer: structs.BasePlayer{TeamID: 1}}
	gs := GameState{
		HomeTeamID: 1, AwayTeamID: 2, PuckCarrier: player, PuckLocation: AwayZone,
		HomeStrategy: GamePlaybook{Gameplan: structs.BaseGameplan{
			OffensiveSystem: uint8(structs.Offensive212Forecheck), OffensiveIntensity: 5,
		}},
	}
	weights := EventWeights{StickCheckWeight: 10, BodyCheckWeight: 10}
	ApplySystemModifiersToEventWeights(&gs, &weights)
	if weights.StickCheckWeight != 15 {
		t.Fatalf("2-1-2 turnover pressure yielded stick-check weight %d, want 15", weights.StickCheckWeight)
	}
	defender := &GamePlayer{AgilityMod: 2, PassMod: 1}
	if got := blockedShotCounterChance(&gs, defender); got != 31 {
		t.Fatalf("counter chance = %v, want 31", got)
	}

	gs.PuckCarrier = &GamePlayer{ID: 2, BasePlayer: structs.BasePlayer{TeamID: 2}}
	gs.PuckLocation = HomeZone
	gs.AwayStrategy.Gameplan = gs.HomeStrategy.Gameplan
	gs.HomeStrategy.Gameplan = structs.BaseGameplan{}
	weights = EventWeights{StickCheckWeight: 10, BodyCheckWeight: 10}
	ApplySystemModifiersToEventWeights(&gs, &weights)
	if weights.StickCheckWeight != 15 || blockedShotCounterChance(&gs, defender) != 31 {
		t.Fatal("away offense did not receive the same turnover pressure")
	}

	gs.PuckCarrier = player
	gs.AwayStrategy.Gameplan = structs.BaseGameplan{}
	gs.HomeStrategy.Gameplan.OffensiveSystem = 0
	gs.AwayStrategy.Gameplan.DefensiveSystem = uint8(structs.DefensiveNeutralTrap)
	gs.AwayStrategy.Gameplan.DefensiveIntensity = 5
	gs.PuckLocation = NeutralZone
	weights = EventWeights{StickCheckWeight: 10, BodyCheckWeight: 10}
	ApplySystemModifiersToEventWeights(&gs, &weights)
	if weights.StickCheckWeight != 19 {
		t.Fatalf("neutral trap stick-check weight = %d, want 19", weights.StickCheckWeight)
	}
	if got := blockedShotCounterChance(&gs, defender); got != 30 {
		t.Fatalf("neutral trap counter chance = %v, want 30", got)
	}
	if got := blockedShotCounterChance(&gs, &GamePlayer{AgilityMod: 100, PassMod: 100}); got != 60 {
		t.Fatalf("counter chance upper bound = %v, want 60", got)
	}
	if got := blockedShotCounterChance(&gs, &GamePlayer{AgilityMod: -100, PassMod: -100}); got != 0 {
		t.Fatalf("counter chance lower bound = %v, want 0", got)
	}
}

func TestMomentumShotWeightDiagnostics(t *testing.T) {
	passCounts := []int{0, 1, 3, 6, 9, 12}
	for _, passSetting := range []struct {
		name   string
		weight int8
	}{
		{"low", 8},
		{"middle", 15},
		{"high", 25},
	} {
		t.Run(passSetting.name, func(t *testing.T) {
			playerAllocation := structs.Allocations{
				AGZShot: 15, AGZPass: 15, AGZPassBack: 5,
				AZShot: 15, AZPass: 15, AZLongPass: 10, AZAgility: 15,
			}
			lineAllocation := playerAllocation
			lineAllocation.AGZPass = passSetting.weight
			lineAllocation.AZPass = passSetting.weight
			first := &GamePlayer{
				ID: 1, BasePlayer: structs.BasePlayer{TeamID: 1, Allocations: playerAllocation}, PassMod: 1,
			}
			second := &GamePlayer{
				ID: 2, BasePlayer: structs.BasePlayer{TeamID: 1, Allocations: playerAllocation}, PassMod: 1,
			}
			gs := GameState{
				HomeTeamID: 1, AwayTeamID: 2, PuckCarrier: first,
				HomeStrategy: GamePlaybook{Forwards: []LineStrategy{{Allocations: lineAllocation}}},
				AwayStrategy: GamePlaybook{Defenders: []LineStrategy{{}}},
			}
			gs.ResetMomentum()
			passes := 0
			lastGoalChance, lastZoneChance := -1.0, -1.0
			t.Log("PassMod=1.0, fixed team/player weights; shot probability is per event decision, not per game")
			for _, target := range passCounts {
				for passes < target {
					next := first
					if gs.PuckCarrier == first {
						next = second
					}
					gs.SetPuckBearer(next, false, true)
					passes++
				}
				gs.PuckLocation = AwayGoal
				goalWeights := calculateOffensiveEventWeights(&gs)
				goalWeights.ShotWeight = calculateShotWeight(goalWeights.ShotWeight, gs.GetConsecutivePassingBonus())
				goalChance := diagnosticShotProbability(goalWeights, true)
				gs.PuckLocation = AwayZone
				zoneWeights := calculateOffensiveEventWeights(&gs)
				zoneWeights.ShotWeight = calculateShotWeight(zoneWeights.ShotWeight, gs.GetConsecutivePassingBonus())
				zoneChance := diagnosticShotProbability(zoneWeights, false)
				if goalChance < lastGoalChance || zoneChance < lastZoneChance {
					t.Fatalf("shot probability decreased after successful passes: goal %.4f -> %.4f, zone %.4f -> %.4f",
						lastGoalChance, goalChance, lastZoneChance, zoneChance)
				}
				t.Logf("passes=%2d momentum=%6.3f goal-zone: shot-weight=%2d chance=%5.1f%%; offensive-zone: shot-weight=%2d chance=%5.1f%%",
					passes, gs.Momentum, goalWeights.ShotWeight, 100*goalChance, zoneWeights.ShotWeight, 100*zoneChance)
				lastGoalChance, lastZoneChance = goalChance, zoneChance
			}
		})
	}
}

func TestGoalZoneShotWeightDoesNotJumpWithMomentum(t *testing.T) {
	player := &GamePlayer{
		ID: 1, BasePlayer: structs.BasePlayer{TeamID: 1, Allocations: structs.Allocations{AGZShot: 15}},
	}
	gs := GameState{
		HomeTeamID: 1, AwayTeamID: 2, PuckCarrier: player, PuckLocation: AwayGoal,
		HomeStrategy: GamePlaybook{Forwards: []LineStrategy{{Allocations: structs.Allocations{AGZShot: 15}}}},
		AwayStrategy: GamePlaybook{Defenders: []LineStrategy{{}}},
	}
	for _, momentum := range []float64{-0.8, 0, 0.999, 1, 1.999, 2} {
		gs.Momentum = momentum
		if got := CalculateEventWeights(&gs).ShotWeight; got != 30 {
			t.Errorf("momentum %.3f: shot weight = %d, want 30", momentum, got)
		}
	}
}

func TestMomentumShotBonus(t *testing.T) {
	for _, tc := range []struct {
		momentum float64
		bonus    float64
	}{
		{initialMomentum - 0.2, 0},
		{initialMomentum, 0},
		{initialMomentum + 0.25, 0.375},
		{initialMomentum + 0.45, 0.675},
		{initialMomentum + 4.45, 6.675},
	} {
		got := calculateMomentumShotBonus(2, tc.momentum)
		if math.Abs(got-tc.bonus) > 1e-12 {
			t.Errorf("momentum %v: shot bonus = %v, want %v", tc.momentum, got, tc.bonus)
		}
	}
}

func TestMomentumShotBonusTracksPassesAndTurnover(t *testing.T) {
	first := &GamePlayer{ID: 1, BasePlayer: structs.BasePlayer{TeamID: 1}, PassMod: 1}
	teammate := &GamePlayer{ID: 2, BasePlayer: structs.BasePlayer{TeamID: 1}, PassMod: 1}
	opponent := &GamePlayer{ID: 3, BasePlayer: structs.BasePlayer{TeamID: 2}, PassMod: 1}
	gs := GameState{PuckCarrier: first}
	gs.ResetMomentum()

	lastBonus := 0.0
	for i, player := range []*GamePlayer{teammate, first} {
		gs.SetPuckBearer(player, false, true)
		got := calculateMomentumShotBonus(2, gs.Momentum)
		if got <= lastBonus {
			t.Errorf("after %d passes: bonus = %v, want greater than %v", i+1, got, lastBonus)
		}
		lastBonus = got
	}
	gs.SetPuckBearer(opponent, false, false)
	if got := calculateMomentumShotBonus(2, gs.Momentum); got != 0 {
		t.Errorf("after turnover: bonus = %v, want 0", got)
	}
}

// These fixture probabilities use the current offensive-zone cutoff ordering and draw range.
func diagnosticShotProbability(weights EventWeights, goalZone bool) float64 {
	otherWeights := weights.StickCheckWeight + weights.BodyCheckWeight + weights.PassWeight
	if goalZone {
		otherWeights += weights.PassBackWeight
	} else {
		otherWeights += weights.LongPassWeight + weights.AgilityWeight
	}
	return float64(weights.ShotWeight) / float64(otherWeights+weights.ShotWeight)
}
