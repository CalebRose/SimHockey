package engine

import (
	"math"
	"math/rand"
	"testing"

	util "github.com/CalebRose/SimHockey/_util"
	"github.com/CalebRose/SimHockey/structs"
)

func TestCalculatePenaltyChanceCanTrigger(t *testing.T) {
	t.Setenv("GODEBUG", "randseednop=0")
	rand.Seed(42)
	hits := 0
	const trials = 100000
	for i := 0; i < trials; i++ {
		if CalculatePenaltyChance() {
			hits++
		}
	}
	if hits == 0 {
		t.Fatal("CalculatePenaltyChance never triggered in 100,000 trials")
	}
	// Expected ~300 hits (0.30% at neutral intensity 5); allow generous statistical bounds [220, 400].
	if hits < 220 || hits > 400 {
		t.Fatalf("CalculatePenaltyChance hit count %d out of expected ~300 range", hits)
	}

	// Verify higher intensity (> 5) measurably raises check penalty risk.
	highHits := 0
	for i := 0; i < trials; i++ {
		if CalculatePenaltyChanceForIntensity(10) {
			highHits++
		}
	}
	if highHits <= hits {
		t.Fatalf("expected intensity 10 penalty hits (%d) > neutral intensity 5 (%d)", highHits, hits)
	}
}

func TestSelectPenaltyDistributionAndGoalZoneFiltering(t *testing.T) {
	t.Setenv("GODEBUG", "randseednop=0")
	rand.Seed(7)
	// Disciplined, low-aggression skater should only qualify for very low-threshold penalties,
	// even in Goal Zones (id == 2).
	disciplined := &GamePlayer{
		ID:         99,
		BasePlayer: structs.BasePlayer{Position: Forward, Aggression: 20, Discipline: 85},
	}
	goalZonePenalties := GetPenaltiesByID(disciplined, 2, StickCheck)
	if len(goalZonePenalties) != 0 {
		t.Fatalf("disciplined player should not qualify for high-aggression goal-zone StickCheck penalties, got %d", len(goalZonePenalties))
	}
	// General context with Aggression 20, Discipline 85 only matches "Too many men" (aggReq=10, disReq=90).
	generalPenalties := GetPenaltiesByID(disciplined, 2, General)
	if len(generalPenalties) != 1 || generalPenalties[0].PenaltyName != "Too many men on the ice" {
		t.Fatalf("unexpected general penalties for disciplined skater: %+v", generalPenalties)
	}
	// Single-item list MUST select index 0 every time (previously index 0 was never selectable).
	for i := 0; i < 50; i++ {
		p := SelectPenalty(disciplined, 2, General)
		if p.PenaltyID != 39 {
			t.Fatalf("SelectPenalty returned %+v, want PenaltyID 39", p)
		}
	}
}

func TestPenalizedCenterAndRotatedLineReturnFromPenaltyBox(t *testing.T) {
	c1 := &GamePlayer{ID: 1, BasePlayer: structs.BasePlayer{TeamID: 1, Position: Center}}
	f1 := &GamePlayer{ID: 2, BasePlayer: structs.BasePlayer{TeamID: 1, Position: Forward}}
	f2 := &GamePlayer{ID: 3, BasePlayer: structs.BasePlayer{TeamID: 1, Position: Forward}}
	c2 := &GamePlayer{ID: 4, BasePlayer: structs.BasePlayer{TeamID: 1, Position: Center}}
	f3 := &GamePlayer{ID: 5, BasePlayer: structs.BasePlayer{TeamID: 1, Position: Forward}}
	f4 := &GamePlayer{ID: 6, BasePlayer: structs.BasePlayer{TeamID: 1, Position: Forward}}
	d1 := &GamePlayer{ID: 7, BasePlayer: structs.BasePlayer{TeamID: 1, Position: Defender}}
	d2 := &GamePlayer{ID: 8, BasePlayer: structs.BasePlayer{TeamID: 1, Position: Defender}}

	gs := GameState{
		HomeTeamID: 1, AwayTeamID: 2,
		HomeStrategy: GamePlaybook{
			Forwards: []LineStrategy{
				{Players: []*GamePlayer{c1, f1, f2}},
				{Players: []*GamePlayer{c2, f3, f4}},
			},
			Defenders: []LineStrategy{{Players: []*GamePlayer{d1, d2}}},
		},
	}

	// Penalize Center c1 and Forward f1 on Line 1
	pCenter := Penalty{PenaltyID: 26, Severity: MinorPenalty, PenalizedPlayerID: c1.ID, PenalizedPlayerPosition: Center}
	pWing := Penalty{PenaltyID: 25, Severity: MinorPenalty, PenalizedPlayerID: f1.ID, PenalizedPlayerPosition: Forward}
	HandlePenaltyLogic(&gs, pCenter, 120, c1)
	HandlePenaltyLogic(&gs, pWing, 120, f1)

	if !c1.IsOut || !f1.IsOut || !gs.HomeStrategy.CenterOut || !gs.HomeStrategy.Forward1Out {
		t.Fatalf("expected c1/f1 and slots to be marked out")
	}
	if c1.Stats.PenaltyMinutes != 2 || gs.HomeTeamStats.PenaltyMinutes != 4 {
		t.Fatalf("expected penalty minutes in minutes (player=2, team=4), got player=%d team=%d",
			c1.Stats.PenaltyMinutes, gs.HomeTeamStats.PenaltyMinutes)
	}

	// Rotate to Line 2 BEFORE penalties expire
	gs.HomeStrategy.CurrentForwards = 1
	gs.TimeOnClock = 600
	gs.SecondsConsumed = 120
	reduceTimeOnClock(&gs)

	if c1.IsOut {
		t.Fatal("penalized Center remained IsOut after penalty expired")
	}
	if f1.IsOut {
		t.Fatal("penalized Forward remained IsOut after penalty expired")
	}
	if gs.HomeStrategy.CenterOut || gs.HomeStrategy.Forward1Out {
		t.Fatalf("position out flags stayed stuck after line rotation: CenterOut=%v Forward1Out=%v",
			gs.HomeStrategy.CenterOut, gs.HomeStrategy.Forward1Out)
	}
	if gs.IsPowerPlay || gs.PowerPlayTeamID != 0 {
		t.Fatalf("power play state did not clear: IsPowerPlay=%v TeamID=%d", gs.IsPowerPlay, gs.PowerPlayTeamID)
	}
}

func TestGetCenterRespectsCenterSlotAndFallsBackToDefenders(t *testing.T) {
	wingerAtCenter := &GamePlayer{ID: 10, BasePlayer: structs.BasePlayer{TeamID: 1, Position: Forward, Faceoffs: 45}}
	naturalCenterOnWing := &GamePlayer{ID: 11, BasePlayer: structs.BasePlayer{TeamID: 1, Position: Center, Faceoffs: 20}}
	winger2 := &GamePlayer{ID: 12, BasePlayer: structs.BasePlayer{TeamID: 1, Position: Forward}}
	d1 := &GamePlayer{ID: 20, BasePlayer: structs.BasePlayer{TeamID: 1, Position: Defender}}

	gs := GameState{
		HomeTeamID: 1,
		HomeStrategy: GamePlaybook{
			Forwards:  []LineStrategy{{Players: []*GamePlayer{wingerAtCenter, naturalCenterOnWing, winger2}}},
			Defenders: []LineStrategy{{Players: []*GamePlayer{d1}}},
		},
	}

	// Slot 0 (CenterID) should take faceoffs even if Position is "F"
	if got := gs.GetCenter(true); got.ID != wingerAtCenter.ID {
		t.Fatalf("GetCenter = %d, want CenterID slot player %d", got.ID, wingerAtCenter.ID)
	}

	// If all 3 forwards are penalized/out, GetCenter must fall back to Defenders instead of returning ID=0
	wingerAtCenter.IsOut = true
	naturalCenterOnWing.IsOut = true
	winger2.IsOut = true
	if got := gs.GetCenter(true); got.ID != d1.ID {
		t.Fatalf("GetCenter fallback = %d, want defender %d", got.ID, d1.ID)
	}
}

func TestShootoutSuddenDeathGivesBothTeamsEqualAttempts(t *testing.T) {
	// Make Home shooters always score in rounds 1..3 = miss, round 4 = score,
	// and Away shooters also score in round 4 so round 4 MUST tie instead of Home walking off.
	makeShooter := func(id uint, teamID uint16, acc, pwr float64) *GamePlayer {
		return &GamePlayer{
			ID: id, BasePlayer: structs.BasePlayer{TeamID: teamID, Position: Forward},
			CloseShotAccMod: acc, CloseShotPowerMod: pwr,
		}
	}
	// Rounds 1-3 (indices 0,1,2): both miss (acc=-0.99); Round 4 (index 3): both score (acc=1e9, pwr=1e9);
	// Round 5 (index 4): Home misses, Away scores -> Away MUST win 2-1!
	h := []*GamePlayer{
		makeShooter(1, 1, -0.99, 0),
		makeShooter(2, 1, -0.99, 0),
		makeShooter(3, 1, -0.99, 0),
		makeShooter(4, 1, 1e9, 1e9),
		makeShooter(5, 1, -0.99, 0),
		makeShooter(6, 1, -0.99, 0),
	}
	a := []*GamePlayer{
		makeShooter(11, 2, -0.99, 0),
		makeShooter(12, 2, -0.99, 0),
		makeShooter(13, 2, -0.99, 0),
		makeShooter(14, 2, 1e9, 1e9),
		makeShooter(15, 2, 1e9, 1e9),
		makeShooter(16, 2, -0.99, 0),
	}
	gs := GameState{
		HomeTeamID: 1, AwayTeamID: 2,
		HomeStrategy: GamePlaybook{
			Forwards:       []LineStrategy{{Players: h[:3]}, {Players: h[3:]}},
			Goalies:        []LineStrategy{{Players: []*GamePlayer{{ID: 100, BasePlayer: structs.BasePlayer{TeamID: 1, Position: Goalie}}}}},
			ShootoutLineUp: structs.ShootoutPlayerIDs{Shooter1ID: 1, Shooter2ID: 2, Shooter3ID: 3, Shooter4ID: 4, Shooter5ID: 5, Shooter6ID: 6},
		},
		AwayStrategy: GamePlaybook{
			Forwards:       []LineStrategy{{Players: a[:3]}, {Players: a[3:]}},
			Goalies:        []LineStrategy{{Players: []*GamePlayer{{ID: 200, BasePlayer: structs.BasePlayer{TeamID: 2, Position: Goalie}}}}},
			ShootoutLineUp: structs.ShootoutPlayerIDs{Shooter1ID: 11, Shooter2ID: 12, Shooter3ID: 13, Shooter4ID: 14, Shooter5ID: 15, Shooter6ID: 16},
		},
	}

	HandleOvertimeShootout(&gs)
	if gs.HomeTeamShootoutScore != 1 || gs.AwayTeamShootoutScore != 2 {
		t.Fatalf("shootout score = Home %d - Away %d, want Home 1 - Away 2 (Away must get Round 4 equalizer and Round 5 winner)",
			gs.HomeTeamShootoutScore, gs.AwayTeamShootoutScore)
	}
}

func TestShootoutRespectsConfiguredShotType(t *testing.T) {
	// Skater has strictly stronger Long Shot than Close Shot, so auto would pick Long (WSShootoutID).
	// Explicitly configuring Shooter1ShotType = 1 must force Close Shot (CSShootoutID).
	skater := &GamePlayer{
		ID: 1,
		BasePlayer: structs.BasePlayer{
			TeamID: 1, Position: Forward,
			CloseShotAccuracy: 10, CloseShotPower: 10,
			LongShotAccuracy: 40, LongShotPower: 40,
		},
		CloseShotAccMod: 1e9, CloseShotPowerMod: 1e9,
		LongShotAccMod: 1e9, LongShotPowerMod: 1e9,
	}
	gs := GameState{
		HomeTeamID: 1, AwayTeamID: 2, PuckCarrier: skater,
		HomeStrategy: GamePlaybook{
			ShootoutLineUp: structs.ShootoutPlayerIDs{Shooter1ID: 1, Shooter1ShotType: 1},
		},
		AwayStrategy: GamePlaybook{
			Goalies: []LineStrategy{{Players: []*GamePlayer{{ID: 20, BasePlayer: structs.BasePlayer{TeamID: 2, Position: Goalie}}}}},
		},
	}
	HandleShootoutAttempt(&gs)
	if len(gs.Collector.PlayByPlays) != 1 || gs.Collector.PlayByPlays[0].EventID != CSShootoutID {
		t.Fatalf("configured Close ShotType=1 produced EventID=%d, want CSShootoutID (%d)",
			gs.Collector.PlayByPlays[0].EventID, CSShootoutID)
	}

	// Flip to ShotType = 2 (Long)
	gs.HomeStrategy.ShootoutLineUp.Shooter1ShotType = 2
	HandleShootoutAttempt(&gs)
	if gs.Collector.PlayByPlays[1].EventID != WSShootoutID {
		t.Fatalf("configured Long ShotType=2 produced EventID=%d, want WSShootoutID (%d)",
			gs.Collector.PlayByPlays[1].EventID, WSShootoutID)
	}
}

func TestReboundLocationAndSystemAttributeModifiers(t *testing.T) {
	for i := 0; i < 30; i++ {
		if loc := GetPuckLocationAfterMiss(1, 1); loc != AwayGoal && loc != AwayZone {
			t.Fatalf("home miss rebounded to %q, want AwayGoal or AwayZone", loc)
		}
		if loc := GetPuckLocationAfterMiss(2, 1); loc != HomeGoal && loc != HomeZone {
			t.Fatalf("away miss rebounded to %q, want HomeGoal or HomeZone", loc)
		}
	}

	// Verify loadGamePlaybook applies system compatibility modifiers to skaters (including OneTimerMod) and skips goalies.
	pb := structs.PlayBookDTO{
		CollegeRoster: []structs.CollegePlayer{
			{BasePlayer: structs.BasePlayer{Position: Forward, Archetype: util.Grinder, Passing: 20, OneTimer: 20}},
			{BasePlayer: structs.BasePlayer{Position: Goalie, Archetype: util.Butterfly, Goalkeeping: 20, GoalieStamina: 80}},
		},
		Gameplan: structs.BaseGameplan{
			OffensiveSystem: uint8(structs.Offensive212Forecheck), // Grinder +4
			DefensiveSystem: uint8(structs.DefensiveNeutralTrap),  // Grinder +5 (+1 pos bonus = +10 -> 1.10x)
		},
	}
	pb.CollegeRoster[0].ID = 1
	pb.CollegeRoster[1].ID = 2
	gp := loadGamePlaybook(true, true, pb, 1, "A", 1.0)
	skater := gp.RosterMap[1]
	goalie := gp.RosterMap[2]
	if math.Abs(skater.PassMod-2.2) > 1e-9 || math.Abs(skater.OneTimerMod-2.2) > 1e-9 {
		t.Fatalf("system attribute modifier (+10%%) not applied to skater: PassMod=%v OneTimerMod=%v", skater.PassMod, skater.OneTimerMod)
	}
	if math.Abs(goalie.GoalkeepingMod-2.0) > 1e-9 {
		t.Fatalf("system attribute modifier should skip goalie: GoalkeepingMod=%v", goalie.GoalkeepingMod)
	}
	if goalie.CurrentStamina != 80 {
		t.Fatalf("goalie CurrentStamina = %d, want GoalieStamina 80", goalie.CurrentStamina)
	}
}

func TestIndividualDefenseChecksDefensiveLaneDenialAndOffensiveCap(t *testing.T) {
	attacker := &GamePlayer{
		ID: 1,
		BasePlayer: structs.BasePlayer{
			TeamID: 1, Position: Forward,
			Allocations: structs.Allocations{
				AZShot: 10, AZPass: 10, AZLongPass: 10, AZAgility: 10,
				NAgility: 10, NPass: 10,
			},
		},
	}
	defStickPlayer := &GamePlayer{
		ID: 2,
		BasePlayer: structs.BasePlayer{
			TeamID: 2, Position: Defender,
			Allocations: structs.Allocations{DZStickCheck: 10, DZBodyCheck: -10, NStickCheck: 10, NBodyCheck: -10},
		},
	}
	gs := GameState{
		HomeTeamID: 1, AwayTeamID: 2, PuckCarrier: attacker, PuckLocation: AwayZone, Momentum: initialMomentum,
		HomeStrategy: GamePlaybook{
			Forwards: []LineStrategy{{
				Players:     []*GamePlayer{attacker},
				Allocations: structs.Allocations{AZShot: 25, AZPass: 15, AZLongPass: 10, AZAgility: 10, NAgility: 25, NPass: 5},
			}},
		},
		AwayStrategy: GamePlaybook{
			Forwards:  []LineStrategy{{}},
			Defenders: []LineStrategy{{Players: []*GamePlayer{defStickPlayer}, Allocations: structs.Allocations{DZStickCheck: 10, DZBodyCheck: 10, NStickCheck: 10, NBodyCheck: 10}}},
			Gameplan:  structs.BaseGameplan{DefensiveSystem: uint8(structs.DefensiveZone), DefensiveIntensity: 10},
		},
	}

	w := CalculateEventWeights(&gs)
	// 1. Offensive AZ sum (25+10-1 + 15+10 + 10+10 + 10+10 = 99) must be capped to <= 60
	offSum := w.ShotWeight + w.PassWeight + w.LongPassWeight + w.AgilityWeight
	if offSum > 60 {
		t.Fatalf("offensive AZ sum = %d, want capped <= 60", offSum)
	}
	// 2. Individual defending player's +10 StickCheck / -10 BodyCheck must shift ratio to 29/1
	if w.StickCheckWeight <= w.BodyCheckWeight {
		t.Fatalf("individual defending skater StickCheck/BodyCheck ignored: stick=%d body=%d", w.StickCheckWeight, w.BodyCheckWeight)
	}
	// 3. Defensive Zone's DZ PassBonus (+4 * 2 = +8) must REDUCE opponent PassWeight, not increase it
	passBefore := w.PassWeight
	ApplySystemModifiersToEventWeights(&gs, &w)
	if w.PassWeight >= passBefore {
		t.Fatalf("DefensiveZone PassBonus increased/kept opponent PassWeight (%d -> %d); expected decrease", passBefore, w.PassWeight)
	}
}

func TestPlusMinus4v4AndGoalieTotalStamina(t *testing.T) {
	scorer := &GamePlayer{ID: 1, BasePlayer: structs.BasePlayer{TeamID: 1, Position: Forward}}
	assister := &GamePlayer{ID: 2, BasePlayer: structs.BasePlayer{TeamID: 1, Position: Forward}}
	d1 := &GamePlayer{ID: 3, BasePlayer: structs.BasePlayer{TeamID: 1, Position: Defender}}
	opp := &GamePlayer{ID: 4, BasePlayer: structs.BasePlayer{TeamID: 2, Position: Forward}}
	gHome := &GamePlayer{ID: 10, BasePlayer: structs.BasePlayer{TeamID: 1, Position: Goalie}, CurrentStamina: 90}
	gAway := &GamePlayer{ID: 20, BasePlayer: structs.BasePlayer{TeamID: 2, Position: Goalie}, CurrentStamina: 90}

	gs := GameState{
		HomeTeamID: 1, AwayTeamID: 2, PuckCarrier: scorer, AssistingPlayer: assister,
		// Simulate 4-on-4 (IsPowerPlay=true, PowerPlayTeamID=0)
		IsPowerPlay: true, PowerPlayTeamID: 0,
		HomeStrategy: GamePlaybook{
			Forwards:  []LineStrategy{{Players: []*GamePlayer{scorer, assister}}},
			Defenders: []LineStrategy{{Players: []*GamePlayer{d1}}},
			Goalies:   []LineStrategy{{Players: []*GamePlayer{gHome}}},
		},
		AwayStrategy: GamePlaybook{
			Forwards:  []LineStrategy{{Players: []*GamePlayer{opp}}},
			Defenders: []LineStrategy{{Players: []*GamePlayer{}}},
			Goalies:   []LineStrategy{{Players: []*GamePlayer{gAway}}},
		},
	}
	gs.HomeStrategy.InitializeStamina()
	if gs.HomeStrategy.Goalies[0].TotalStamina <= 0 ||
		gs.HomeStrategy.Goalies[0].TotalStamina != gs.HomeStrategy.Goalies[0].CurrentStamina {
		t.Fatalf("goalie TotalStamina not initialized: total=%d current=%d",
			gs.HomeStrategy.Goalies[0].TotalStamina, gs.HomeStrategy.Goalies[0].CurrentStamina)
	}

	gs.IncrementScore(true)
	if scorer.Stats.PlusMinus != 1 || assister.Stats.PlusMinus != 1 || d1.Stats.PlusMinus != 1 || opp.Stats.PlusMinus != -1 {
		t.Fatalf("unexpected +/- after 4v4 goal: scorer=%d assister=%d d1=%d opp=%d",
			scorer.Stats.PlusMinus, assister.Stats.PlusMinus, d1.Stats.PlusMinus, opp.Stats.PlusMinus)
	}
	if gs.HomeTeamStats.EvenStrengthGoals != 1 || gs.HomeTeamStats.PowerPlayGoals != 0 || gs.HomeTeamStats.ShorthandedGoals != 0 {
		t.Fatalf("4v4 goal misclassified: ES=%d PP=%d SH=%d",
			gs.HomeTeamStats.EvenStrengthGoals, gs.HomeTeamStats.PowerPlayGoals, gs.HomeTeamStats.ShorthandedGoals)
	}
}

func TestPerGameDeviationsFluctuateWithinBounds(t *testing.T) {
	t.Setenv("GODEBUG", "randseednop=0")
	rand.Seed(123)
	base := structs.CollegePlayer{
		BasePlayer: structs.BasePlayer{
			Discipline: 50, Aggression: 50, InjuryRating: 50,
			DisciplineDeviation: 15, InjuryDeviation: 10,
		},
	}
	base.ID = 7
	seenDisc, seenAgg, seenInj := map[uint8]bool{}, map[uint8]bool{}, map[uint8]bool{}
	for i := 0; i < 200; i++ {
		gp := LoadCollegePlayer(base, 1, "A", true, 1.0)
		if gp.Discipline < 35 || gp.Discipline > 65 {
			t.Fatalf("Discipline %d out of [35, 65]", gp.Discipline)
		}
		if gp.Aggression < 35 || gp.Aggression > 65 {
			t.Fatalf("Aggression %d out of [35, 65]", gp.Aggression)
		}
		if gp.InjuryRating < 40 || gp.InjuryRating > 60 {
			t.Fatalf("InjuryRating %d out of [40, 60]", gp.InjuryRating)
		}
		seenDisc[gp.Discipline] = true
		seenAgg[gp.Aggression] = true
		seenInj[gp.InjuryRating] = true
	}
	if len(seenDisc) < 5 || len(seenAgg) < 5 || len(seenInj) < 5 {
		t.Fatalf("deviations did not vary across loads: disc=%d agg=%d inj=%d", len(seenDisc), len(seenAgg), len(seenInj))
	}
	// Clamping edge check
	low := structs.CollegePlayer{
		BasePlayer: structs.BasePlayer{Discipline: 5, Aggression: 95, InjuryRating: 5, DisciplineDeviation: 20, InjuryDeviation: 20},
	}
	for i := 0; i < 100; i++ {
		gp := LoadCollegePlayer(low, 1, "A", true, 1.0)
		if gp.Discipline < 1 || gp.Aggression > 100 || gp.InjuryRating < 1 {
			t.Fatalf("clamping violated: disc=%d agg=%d inj=%d", gp.Discipline, gp.Aggression, gp.InjuryRating)
		}
	}
}

func TestSituationalClutchActivatesRevertsAndNeverStacks(t *testing.T) {
	pClutch := &GamePlayer{ID: 1, BasePlayer: structs.BasePlayer{TeamID: 1, Clutch: 1}, PassMod: 2.0, CloseShotPowerMod: 2.0}
	pUltra := &GamePlayer{ID: 2, BasePlayer: structs.BasePlayer{TeamID: 1, Clutch: 2}, PassMod: 2.0}
	pChoke := &GamePlayer{ID: 3, BasePlayer: structs.BasePlayer{TeamID: 2, Clutch: -1}, PassMod: 2.0}
	pNeutral := &GamePlayer{ID: 4, BasePlayer: structs.BasePlayer{TeamID: 2, Clutch: 0}, PassMod: 2.0}

	gs := GameState{
		HomeTeamID: 1, AwayTeamID: 2, Period: 2, TimeOnClock: 400,
		HomeTeamScore: 2, AwayTeamScore: 2,
		HomeStrategy: GamePlaybook{RosterMap: map[uint]*GamePlayer{1: pClutch, 2: pUltra}},
		AwayStrategy: GamePlaybook{RosterMap: map[uint]*GamePlayer{3: pChoke, 4: pNeutral}},
	}

	// Period 2 tied -> NOT clutch yet
	gs.SyncClutchState()
	if gs.clutchActive || math.Abs(pClutch.PassMod-2.0) > 1e-12 {
		t.Fatalf("clutch activated prematurely in Period 2: active=%v PassMod=%v", gs.clutchActive, pClutch.PassMod)
	}

	// Period 3, 8 minutes left, 1-goal game -> CLUTCH ACTIVE (+5% / +10% / -5%)
	gs.Period = 3
	gs.TimeOnClock = 480
	gs.HomeTeamScore = 3
	gs.AwayTeamScore = 2
	gs.SyncClutchState()
	gs.SyncClutchState() // repeated calls must NOT stack
	if !gs.clutchActive ||
		math.Abs(pClutch.PassMod-2.10) > 1e-9 ||
		math.Abs(pUltra.PassMod-2.20) > 1e-9 ||
		math.Abs(pChoke.PassMod-1.90) > 1e-9 ||
		math.Abs(pNeutral.PassMod-2.00) > 1e-9 {
		t.Fatalf("unexpected clutch modifiers: active=%v clutch=%v ultra=%v choke=%v neutral=%v",
			gs.clutchActive, pClutch.PassMod, pUltra.PassMod, pChoke.PassMod, pNeutral.PassMod)
	}

	// Home scores to lead by 2 -> CLUTCH REVERTS cleanly back to baseline
	gs.HomeTeamScore = 4
	gs.SyncClutchState()
	if gs.clutchActive ||
		math.Abs(pClutch.PassMod-2.0) > 1e-9 ||
		math.Abs(pUltra.PassMod-2.0) > 1e-9 ||
		math.Abs(pChoke.PassMod-2.0) > 1e-9 {
		t.Fatalf("clutch did not revert cleanly when lead grew to 2: active=%v clutch=%v ultra=%v choke=%v",
			gs.clutchActive, pClutch.PassMod, pUltra.PassMod, pChoke.PassMod)
	}

	// Playoff game -> CLUTCH ACTIVE even in Period 1 with 2-goal lead
	gs.Period = 1
	gs.IsPlayoffGame = true
	gs.SyncClutchState()
	if !gs.clutchActive || math.Abs(pClutch.PassMod-2.10) > 1e-9 {
		t.Fatalf("playoff game did not activate clutch: active=%v PassMod=%v", gs.clutchActive, pClutch.PassMod)
	}
}

func TestShutoutGWGAndGoalieOvertimeLosses(t *testing.T) {
	p1 := &GamePlayer{ID: 1, BasePlayer: structs.BasePlayer{TeamID: 1, Position: Forward}}
	p2 := &GamePlayer{ID: 2, BasePlayer: structs.BasePlayer{TeamID: 1, Position: Forward}}
	p3 := &GamePlayer{ID: 3, BasePlayer: structs.BasePlayer{TeamID: 2, Position: Forward}}
	gHome := &GamePlayer{ID: 10, BasePlayer: structs.BasePlayer{TeamID: 1, Position: Goalie}}
	gAway := &GamePlayer{ID: 20, BasePlayer: structs.BasePlayer{TeamID: 2, Position: Goalie}}

	// Case 1: Home wins 2-0 shutout -> p1 gets GWG (1st goal), Home goalie & team get shutout.
	gs := GameState{
		HomeTeamID: 1, AwayTeamID: 2,
		HomeStrategy: GamePlaybook{
			Forwards:  []LineStrategy{{Players: []*GamePlayer{p1, p2}}},
			Defenders: []LineStrategy{{}},
			Goalies:   []LineStrategy{{Players: []*GamePlayer{gHome}}},
		},
		AwayStrategy: GamePlaybook{
			Forwards:  []LineStrategy{{Players: []*GamePlayer{p3}}},
			Defenders: []LineStrategy{{}},
			Goalies:   []LineStrategy{{Players: []*GamePlayer{gAway}}},
		},
	}
	gs.PuckCarrier = p1
	gs.AssistingPlayer = &GamePlayer{}
	gs.IncrementScore(true)
	gs.PuckCarrier = p2
	gs.AssistingPlayer = &GamePlayer{}
	gs.IncrementScore(true)
	gs.CalculateWinner()

	if gs.HomeTeamStats.Shutouts != 1 || gHome.Stats.Shutouts != 1 {
		t.Fatalf("expected shutout credited to team and goalie, got team=%d goalie=%d",
			gs.HomeTeamStats.Shutouts, gHome.Stats.Shutouts)
	}
	if p1.Stats.GameWinningGoals != 1 || p2.Stats.GameWinningGoals != 0 {
		t.Fatalf("expected p1 to get GWG (1st goal of 2-0), got p1=%d p2=%d",
			p1.Stats.GameWinningGoals, p2.Stats.GameWinningGoals)
	}

	// Case 2: Overtime 2-1 win -> losing goalie gets OvertimeLosses=1, 2nd goal scorer gets GWG, no shutout.
	p1OT := &GamePlayer{ID: 1, BasePlayer: structs.BasePlayer{TeamID: 1, Position: Forward}}
	p2OT := &GamePlayer{ID: 2, BasePlayer: structs.BasePlayer{TeamID: 1, Position: Forward}}
	p3OT := &GamePlayer{ID: 3, BasePlayer: structs.BasePlayer{TeamID: 2, Position: Forward}}
	gH2 := &GamePlayer{ID: 10, BasePlayer: structs.BasePlayer{TeamID: 1, Position: Goalie}}
	gA2 := &GamePlayer{ID: 20, BasePlayer: structs.BasePlayer{TeamID: 2, Position: Goalie}}
	gsOT := GameState{
		HomeTeamID: 1, AwayTeamID: 2, IsOvertime: true, Period: 4,
		HomeStrategy: GamePlaybook{
			Forwards:  []LineStrategy{{Players: []*GamePlayer{p1OT, p2OT}}},
			Defenders: []LineStrategy{{}},
			Goalies:   []LineStrategy{{Players: []*GamePlayer{gH2}}},
		},
		AwayStrategy: GamePlaybook{
			Forwards:  []LineStrategy{{Players: []*GamePlayer{p3OT}}},
			Defenders: []LineStrategy{{}},
			Goalies:   []LineStrategy{{Players: []*GamePlayer{gA2}}},
		},
	}
	gsOT.PuckCarrier = p1OT
	gsOT.AssistingPlayer = &GamePlayer{}
	gsOT.IncrementScore(true)
	gsOT.PuckCarrier = p3OT
	gsOT.AssistingPlayer = &GamePlayer{}
	gsOT.IncrementScore(false)
	gsOT.PuckCarrier = p2OT
	gsOT.AssistingPlayer = &GamePlayer{}
	gsOT.IncrementScore(true)
	gsOT.CalculateWinner()

	if gA2.Stats.OvertimeLosses != 1 || gA2.Stats.GoalieLosses != 1 {
		t.Fatalf("expected away goalie OTL=1 Losses=1, got OTL=%d Losses=%d", gA2.Stats.OvertimeLosses, gA2.Stats.GoalieLosses)
	}
	if p2OT.Stats.GameWinningGoals != 1 || p1OT.Stats.GameWinningGoals != 0 {
		t.Fatalf("expected p2OT to get GWG (2nd goal of 2-1), got p1=%d p2=%d", p1OT.Stats.GameWinningGoals, p2OT.Stats.GameWinningGoals)
	}
	if gH2.Stats.Shutouts != 0 {
		t.Fatalf("expected no shutout in 2-1 game, got %d", gH2.Stats.Shutouts)
	}
}

func TestMatchPenaltyAndSpecialTeamsModifiers(t *testing.T) {
	f1 := &GamePlayer{ID: 1, BasePlayer: structs.BasePlayer{TeamID: 1, Position: Forward}}
	f2 := &GamePlayer{ID: 2, BasePlayer: structs.BasePlayer{TeamID: 1, Position: Forward}}
	f3 := &GamePlayer{ID: 3, BasePlayer: structs.BasePlayer{TeamID: 1, Position: Forward}}
	bench := &GamePlayer{ID: 4, BasePlayer: structs.BasePlayer{TeamID: 1, Position: Forward}}

	gs := GameState{
		HomeTeamID: 1, AwayTeamID: 2,
		HomeStrategy: GamePlaybook{
			Forwards:     []LineStrategy{{Players: []*GamePlayer{f1, f2, f3}}},
			Defenders:    []LineStrategy{{}},
			BenchPlayers: []*GamePlayer{bench},
		},
		AwayStrategy: GamePlaybook{
			Forwards:  []LineStrategy{{}},
			Defenders: []LineStrategy{{}},
		},
	}
	matchPen := Penalty{PenaltyID: 2, Severity: MatchPenalty, PenalizedPlayerID: f1.ID, PenalizedPlayerPosition: Forward}
	ApplyPenalty(&gs, matchPen, f1)

	if f1.Stats.PenaltyMinutes != 10 || gs.HomeTeamStats.PenaltyMinutes != 10 {
		t.Fatalf("expected 10 PIM for match penalty, got player=%d team=%d", f1.Stats.PenaltyMinutes, gs.HomeTeamStats.PenaltyMinutes)
	}
	if !gs.IsPowerPlay || gs.PowerPlayTeamID != 2 || len(gs.ActivePowerPlays) != 1 || gs.ActivePowerPlays[0].PowerPlayTime != 300 {
		t.Fatalf("expected 5-minute power play for Away on Home match penalty, got PP=%v team=%d active=%+v",
			gs.IsPowerPlay, gs.PowerPlayTeamID, gs.ActivePowerPlays)
	}
	if !f1.ForcedOut || len(gs.HomeStrategy.InjuredPlayers) != 1 {
		t.Fatalf("expected ejected player ForcedOut=true and moved to InjuredPlayers")
	}

	// Verify PowerPlayModifier (Umbrella +4 at int 5) and PenaltyKillModifier (Box +4 at int 5) apply on PP
	ppShooter := &GamePlayer{ID: 20, BasePlayer: structs.BasePlayer{TeamID: 2, Position: Forward}}
	gsPP := GameState{
		HomeTeamID: 1, AwayTeamID: 2, PuckCarrier: ppShooter, PuckLocation: HomeGoal,
		IsPowerPlay: true, PowerPlayTeamID: 2,
		HomeStrategy: GamePlaybook{Gameplan: structs.BaseGameplan{DefensiveSystem: uint8(structs.DefensiveBox), DefensiveIntensity: 5}},
		AwayStrategy: GamePlaybook{Gameplan: structs.BaseGameplan{OffensiveSystem: uint8(structs.OffensiveUmbrella), OffensiveIntensity: 5}},
	}
	wPP := EventWeights{ShotWeight: 20, PassWeight: 15, StickCheckWeight: 15, BodyCheckWeight: 15}
	ApplySystemModifiersToEventWeights(&gsPP, &wPP)
	// Umbrella AGZ (+4 Shot, +5 Pass) + 5v4 base (+4 Shot, +5 Pass) + PP (+4 Shot, +4 Pass) => Shot=32, Pass=29
	// Box DGZ (+4 Stick, +3 Body) with 4v5 scaling (*2/3) + PK (+4 Stick) => Stick=(15+4)*2/3+4=16, Body=(15+3)*2/3=12
	if wPP.ShotWeight != 32 || wPP.PassWeight != 29 || wPP.StickCheckWeight != 16 || wPP.BodyCheckWeight != 12 {
		t.Fatalf("unexpected PP/PK adjusted weights: %+v", wPP)
	}
}

func TestLineReplacementCascadesWithoutDuplicatePlayers(t *testing.T) {
	f1a := &GamePlayer{ID: 101, SubstituteID: 201, BasePlayer: structs.BasePlayer{TeamID: 1, Position: Center}}
	f1b := &GamePlayer{ID: 102, BasePlayer: structs.BasePlayer{TeamID: 1, Position: Forward}}
	f1c := &GamePlayer{ID: 103, BasePlayer: structs.BasePlayer{TeamID: 1, Position: Forward}}
	f2a := &GamePlayer{ID: 201, BasePlayer: structs.BasePlayer{TeamID: 1, Position: Center}}
	f2b := &GamePlayer{ID: 202, BasePlayer: structs.BasePlayer{TeamID: 1, Position: Forward}}
	f2c := &GamePlayer{ID: 203, BasePlayer: structs.BasePlayer{TeamID: 1, Position: Forward}}
	bench := &GamePlayer{ID: 301, BasePlayer: structs.BasePlayer{TeamID: 1, Position: Forward}}

	gp := GamePlaybook{
		CurrentForwards: 1, // Line 2 currently active while Line 1 player is removed
		Forwards: []LineStrategy{
			{Players: []*GamePlayer{f1a, f1b, f1c}},
			{Players: []*GamePlayer{f2a, f2b, f2c}},
		},
		BenchPlayers: []*GamePlayer{bench},
	}

	gp.filterOutPlayer(f1a.ID)

	seen := map[uint]int{}
	for _, line := range gp.Forwards {
		if len(line.Players) != 3 {
			t.Fatalf("expected 3 forwards on every line, got %d", len(line.Players))
		}
		for _, p := range line.Players {
			seen[p.ID]++
		}
	}
	if seen[f1a.ID] != 0 {
		t.Fatalf("removed player %d still present in lines", f1a.ID)
	}
	if seen[f2a.ID] != 1 {
		t.Fatalf("promoted substitute %d should appear exactly once across all lines, got %d", f2a.ID, seen[f2a.ID])
	}
	if seen[bench.ID] != 1 {
		t.Fatalf("bench replacement %d should backfill line 2 exactly once, got %d", bench.ID, seen[bench.ID])
	}
	if len(gp.BenchPlayers) != 0 {
		t.Fatalf("expected bench to be popped once, remaining=%d", len(gp.BenchPlayers))
	}
}

func TestHeightWeightMoraleCompetitivenessAndTrailingSync(t *testing.T) {
	tallHeavy := LoadCollegePlayer(structs.CollegePlayer{
		BasePlayer: structs.BasePlayer{
			Position: Forward, Height: 78, Weight: 230,
			Agility: 70, BodyChecking: 70, StickChecking: 70, Strength: 70, ShotBlocking: 70,
			PlayerMorale: 100, Competitiveness: 9,
		},
	}, 1, "A", false, 1.0)
	tallHeavy.ID = 1
	shortLight := LoadCollegePlayer(structs.CollegePlayer{
		BasePlayer: structs.BasePlayer{
			Position: Forward, Height: 68, Weight: 170,
			Agility: 70, BodyChecking: 70, StickChecking: 70, Strength: 70, ShotBlocking: 70,
			PlayerMorale: 40, Competitiveness: 1,
		},
	}, 1, "A", false, 1.0)
	shortLight.ID = 2

	if tallHeavy.BodyCheckMod <= shortLight.BodyCheckMod || tallHeavy.StickCheckMod <= shortLight.StickCheckMod {
		t.Fatalf("expected tall/heavy high-morale player to have stronger checks than short/light low-morale player: tall=%+v short=%+v", tallHeavy, shortLight)
	}

	// Trailing competitiveness sync must be non-stacking and reverse when score ties.
	p := &GamePlayer{
		ID: 1,
		BasePlayer: structs.BasePlayer{
			TeamID: 1, Position: Forward, Competitiveness: 9, Agility: 80,
		},
	}
	p.CalculateModifiers(true, 1.0)
	baseAgility := p.AgilityMod

	gs := GameState{
		HomeTeamID: 1, AwayTeamID: 2,
		HomeTeamScore: 1, AwayTeamScore: 2, // Home trailing
		HomeStrategy: GamePlaybook{RosterMap: map[uint]*GamePlayer{1: p}},
		AwayStrategy: GamePlaybook{RosterMap: map[uint]*GamePlayer{}},
	}
	gs.SyncClutchState()
	gs.SyncClutchState() // repeat call must not stack
	wantTrailing := baseAgility * trailingCompetitivenessMultiplier(9)
	if math.Abs(p.AgilityMod-wantTrailing) > 1e-9 {
		t.Fatalf("expected non-stacking trailing competitiveness %.6f, got %.6f", wantTrailing, p.AgilityMod)
	}

	gs.HomeTeamScore = 2 // tied again -> revert trailing boost
	gs.SyncClutchState()
	if math.Abs(p.AgilityMod-baseAgility) > 1e-9 {
		t.Fatalf("expected trailing competitiveness to revert to %.6f, got %.6f", baseAgility, p.AgilityMod)
	}
}

func TestForeCheckTriggerAdaptationAndSpecialSituations(t *testing.T) {
	gp := structs.BaseGameplan{
		OffensiveSystem:        uint8(structs.Offensive122Forecheck),
		DefensiveSystem:        uint8(structs.DefensiveAggressiveForecheck),
		OffensiveIntensity:     6,
		DefensiveIntensity:     6,
		ForeCheckTrigger:       2, // When Leading
		SystemAdaptation:       true,
		SpecialSituationSystem: 1, // Umbrella PP / Box PK
	}

	// Tied in Period 2 -> ForeCheckTrigger=2 (When Leading) suppresses forecheck systems
	gsTied := GameState{
		HomeTeamID: 1, AwayTeamID: 2, Period: 2,
		HomeTeamScore: 1, AwayTeamScore: 1,
	}
	offSys, defSys, offInt, defInt := resolveEffectiveSystems(&gsTied, gp, true)
	if offSys != structs.OffensiveCycleGame || defSys != structs.DefensiveBalanced || offInt != 6 || defInt != 6 {
		t.Fatalf("expected tied ForeCheckTrigger=2 fallback to Cycle/Balanced int 6/6, got off=%d def=%d int=%d/%d", offSys, defSys, offInt, defInt)
	}

	// Leading by 2 late in Period 3 -> forecheck allowed initially, then SystemAdaptation dials up trap + defInt
	gsLeadLate := GameState{
		HomeTeamID: 1, AwayTeamID: 2, Period: 3, TimeOnClock: 300,
		HomeTeamScore: 4, AwayTeamScore: 2,
	}
	offSys, defSys, offInt, defInt = resolveEffectiveSystems(&gsLeadLate, gp, true)
	if offSys != structs.Offensive122Forecheck || defSys != structs.DefensiveNeutralTrap || offInt != 5 || defInt != 8 {
		t.Fatalf("expected late lead adaptation 1-2-2/Trap int 5/8, got off=%d def=%d int=%d/%d", offSys, defSys, offInt, defInt)
	}

	// Power Play / Penalty Kill switches to SpecialSituationSystem=1 (Umbrella PP / Box PK)
	gsPP := GameState{
		HomeTeamID: 1, AwayTeamID: 2, Period: 2,
		IsPowerPlay: true, PowerPlayTeamID: 1,
	}
	offSys, _, _, _ = resolveEffectiveSystems(&gsPP, gp, true)
	gsPK := GameState{
		HomeTeamID: 1, AwayTeamID: 2, Period: 2,
		IsPowerPlay: true, PowerPlayTeamID: 2,
	}
	_, defSys, _, _ = resolveEffectiveSystems(&gsPK, gp, true)
	if offSys != structs.OffensiveUmbrella || defSys != structs.DefensiveBox {
		t.Fatalf("expected SpecialSituationSystem=1 -> Umbrella/Box, got off=%d def=%d", offSys, defSys)
	}
}

func TestAGZAgilityAndCoveredPuckFixes(t *testing.T) {
	homeCenter := &GamePlayer{
		ID: 1,
		BasePlayer: structs.BasePlayer{
			TeamID: 1, Position: Center,
			Agility: 85, PuckHandling: 85, Faceoffs: 80,
			Allocations: structs.Allocations{AGZShot: 10, AGZPass: 10, AGZAgility: 8},
		},
	}
	homeWing := &GamePlayer{ID: 11, BasePlayer: structs.BasePlayer{TeamID: 1, Position: Forward, Agility: 70}}
	homeDef := &GamePlayer{ID: 12, BasePlayer: structs.BasePlayer{TeamID: 1, Position: Defender, Agility: 70}}
	homeCenter.CalculateModifiers(true, 1.0)
	homeWing.CalculateModifiers(true, 1.0)
	homeDef.CalculateModifiers(true, 1.0)

	awayCenter := &GamePlayer{ID: 21, BasePlayer: structs.BasePlayer{TeamID: 2, Position: Center, Faceoffs: 75, Agility: 70}}
	awayWing := &GamePlayer{ID: 22, BasePlayer: structs.BasePlayer{TeamID: 2, Position: Forward, Agility: 70}}
	def := &GamePlayer{
		ID: 2,
		BasePlayer: structs.BasePlayer{
			TeamID: 2, Position: Defender,
			BodyChecking: 40, StickChecking: 40, Agility: 70,
			Allocations: structs.Allocations{DGZStickCheck: 10, DGZBodyCheck: 10},
		},
	}
	awayCenter.CalculateModifiers(false, 1.0)
	awayWing.CalculateModifiers(false, 1.0)
	def.CalculateModifiers(false, 1.0)
	goalie := &GamePlayer{ID: 3, BasePlayer: structs.BasePlayer{TeamID: 2, Position: Goalie}}

	gs := GameState{
		HomeTeamID: 1, AwayTeamID: 2,
		PuckCarrier: homeCenter, PuckLocation: AwayGoal,
		HomeStrategy: GamePlaybook{
			Forwards: []LineStrategy{{
				Allocations: structs.Allocations{AGZShot: 15, AGZPass: 15, AGZPassBack: 5, AGZAgility: 15},
				Players:     []*GamePlayer{homeCenter, homeWing},
			}},
			Defenders: []LineStrategy{{Players: []*GamePlayer{homeDef}}},
		},
		AwayStrategy: GamePlaybook{
			Forwards:  []LineStrategy{{Allocations: structs.Allocations{DGZStickCheck: 10, DGZBodyCheck: 10}, Players: []*GamePlayer{awayCenter, awayWing}}},
			Defenders: []LineStrategy{{Allocations: structs.Allocations{DGZStickCheck: 10, DGZBodyCheck: 10}, Players: []*GamePlayer{def}}},
			Goalies:   []LineStrategy{{Players: []*GamePlayer{goalie}}},
		},
	}

	w := CalculateEventWeights(&gs)
	if w.AgilityWeight <= 0 {
		t.Fatalf("expected AGZAgility to populate positive AgilityWeight, got %+v", w)
	}

	handleAGZAgilityCheck(&gs)
	if gs.PuckLocation != AwayGoal {
		t.Fatalf("AGZ agility must remain in AwayGoal rather than jumping to %q", gs.PuckLocation)
	}

	// Verify handleCoveredPuck records FaceoffID + resets carrier & zone faceoff cleanly.
	gsCover := GameState{
		HomeTeamID: 1, AwayTeamID: 2,
		PuckCarrier: homeCenter, PuckLocation: AwayGoal,
		HomeStrategy: gs.HomeStrategy,
		AwayStrategy: gs.AwayStrategy,
	}
	handleCoveredPuck(&gsCover, goalie)
	if len(gsCover.Collector.PlayByPlays) == 0 || gsCover.Collector.PlayByPlays[0].EventID != FaceoffID {
		t.Fatalf("expected handleCoveredPuck to record FaceoffID, got %+v", gsCover.Collector.PlayByPlays)
	}
	if gsCover.PuckCarrier == nil || gsCover.PuckCarrier.ID == 0 {
		t.Fatalf("expected HandleFaceoff inside handleCoveredPuck to award puck after cover")
	}
}

func TestBalanceHRAPowerPlayPKSuppressionAndIntensityDownsides(t *testing.T) {
	// 1. Softened HRA max penalty at 100% capacity is 4.0% (0.96 multiplier vs 0.85 prior).
	awayMod := calculateAttributeModifier(80, ModifierFactor, false, 1.0)
	if math.Abs(awayMod-8.0*0.96) > 1e-9 {
		t.Fatalf("expected 4%% max HRA penalty (%.4f), got %.4f", 8.0*0.96, awayMod)
	}

	// 2. Intensity <= 5 drains 1 stamina/tick; intensity 10 drains faster (3.25/tick) and raises zonePenaltyWeight.
	neutralLine := LineStrategy{TotalStamina: 100, CurrentStamina: 100}
	highIntLine := LineStrategy{TotalStamina: 100, CurrentStamina: 100}
	for i := 0; i < 20; i++ {
		neutralLine.DecrementStaminaForIntensity(5)
		highIntLine.DecrementStaminaForIntensity(10)
	}
	if neutralLine.CurrentStamina != 80 {
		t.Fatalf("expected neutral intensity 5 to drain exactly 20 stamina over 20 ticks, got %d", neutralLine.CurrentStamina)
	}
	if highIntLine.CurrentStamina >= neutralLine.CurrentStamina {
		t.Fatalf("expected intensity 10 (%d) to drain significantly more stamina than intensity 5 (%d)", highIntLine.CurrentStamina, neutralLine.CurrentStamina)
	}

	// 3. PK puck carrier faces 5-on-4 defense surge and offensive suppression.
	pkCarrier := &GamePlayer{ID: 10, BasePlayer: structs.BasePlayer{TeamID: 1, Position: Forward}}
	gsPKCarry := GameState{
		HomeTeamID: 1, AwayTeamID: 2, PuckCarrier: pkCarrier, PuckLocation: NeutralZone,
		IsPowerPlay: true, PowerPlayTeamID: 2, // Away is on PP, Home is PK carrying puck
		HomeStrategy: GamePlaybook{Gameplan: structs.BaseGameplan{OffensiveSystem: 1, OffensiveIntensity: 5}},
		AwayStrategy: GamePlaybook{Gameplan: structs.BaseGameplan{DefensiveSystem: 1, DefensiveIntensity: 10}},
	}
	if zonePenaltyWeight(&gsPKCarry) <= zonePenaltyWeight(&GameState{}) {
		t.Fatalf("expected high defending intensity 10 to raise zonePenaltyWeight above neutral")
	}
	wPK := EventWeights{ShotWeight: 12, PassWeight: 12, AgilityWeight: 12, StickCheckWeight: 15, BodyCheckWeight: 15}
	ApplySystemModifiersToEventWeights(&gsPKCarry, &wPK)
	// PP team defending should get boosted stick/body check weights (> 15) and PK carrier gets damped Agility.
	if wPK.StickCheckWeight <= 15 || wPK.BodyCheckWeight <= 15 || wPK.AgilityWeight >= 15 {
		t.Fatalf("expected 5-on-4 defending pressure and damped PK movement, got %+v", wPK)
	}
}
