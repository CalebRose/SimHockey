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
	// Expected ~100 hits (0.1%); allow generous statistical bounds [50, 175].
	if hits < 50 || hits > 175 {
		t.Fatalf("CalculatePenaltyChance hit count %d out of expected ~100 range", hits)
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
