package engine

import (
	util "github.com/CalebRose/SimHockey/_util"
	"github.com/CalebRose/SimHockey/structs"
)

func clampIntensity(val int) uint8 {
	if val < 1 {
		return 1
	}
	if val > 10 {
		return 10
	}
	return uint8(val)
}

func isForecheckOffensiveSystem(sys structs.OffensiveSystemType) bool {
	return sys == structs.Offensive122Forecheck ||
		sys == structs.Offensive212Forecheck ||
		sys == structs.Offensive113Forecheck
}

func specialSituationSystems(preset uint8) (structs.OffensiveSystemType, structs.DefensiveSystemType, bool) {
	switch preset {
	case 1:
		return structs.OffensiveUmbrella, structs.DefensiveBox, true
	case 2:
		return structs.OffensiveCrashNet, structs.DefensiveCollapsing, true
	case 3:
		return structs.OffensiveEastWestMotion, structs.DefensiveZone, true
	case 4:
		return structs.OffensiveCycleGame, structs.DefensiveNeutralTrap, true
	case 5:
		return structs.OffensiveQuickTransition, structs.DefensiveLeftWingLock, true
	case 6:
		return structs.OffensiveUmbrella, structs.DefensiveCollapsing, true
	case 7:
		return structs.OffensiveEastWestMotion, structs.DefensiveBox, true
	case 8:
		return structs.OffensiveCrashNet, structs.DefensiveBox, true
	default:
		return 0, 0, false
	}
}

// resolveEffectiveSystems applies ForeCheckTrigger, SystemAdaptation, and SpecialSituationSystem
// on top of a team's base gameplan systems and intensities without mutating the stored gameplan.
func resolveEffectiveSystems(gs *GameState, gp structs.BaseGameplan, isHome bool) (structs.OffensiveSystemType, structs.DefensiveSystemType, uint8, uint8) {
	offSys := structs.OffensiveSystemType(gp.OffensiveSystem)
	defSys := structs.DefensiveSystemType(gp.DefensiveSystem)
	offInt := gp.OffensiveIntensity
	defInt := gp.DefensiveIntensity

	myScore, oppScore := gs.HomeTeamScore, gs.AwayTeamScore
	myTeamID := gs.HomeTeamID
	if !isHome {
		myScore, oppScore = gs.AwayTeamScore, gs.HomeTeamScore
		myTeamID = gs.AwayTeamID
	}
	diff := int(myScore) - int(oppScore)

	// 1. ForeCheckTrigger: 0/1=Always, 2=When Leading, 3=When Trailing, 4=Close Games Only (within 1 goal)
	if gp.ForeCheckTrigger >= 2 && gp.ForeCheckTrigger <= 4 {
		forecheckAllowed := false
		switch gp.ForeCheckTrigger {
		case 2:
			forecheckAllowed = diff > 0
		case 3:
			forecheckAllowed = diff < 0
		case 4:
			forecheckAllowed = diff >= -1 && diff <= 1
		}
		if !forecheckAllowed {
			if isForecheckOffensiveSystem(offSys) {
				offSys = structs.OffensiveCycleGame
			}
			if defSys == structs.DefensiveAggressiveForecheck {
				defSys = structs.DefensiveBalanced
			}
		}
	}

	// 2. SystemAdaptation: adjust intensity and posture in late-game or overtime situations
	if gp.SystemAdaptation {
		baseOff := int(offInt)
		if baseOff == 0 {
			baseOff = 5
		}
		baseDef := int(defInt)
		if baseDef == 0 {
			baseDef = 5
		}
		if gs.IsOvertime {
			offInt = clampIntensity(baseOff + 1)
			defInt = clampIntensity(baseDef + 1)
		} else if gs.Period >= 3 {
			if diff >= 1 {
				// Protecting a lead: tighten defensive intensity and dial back offensive risk
				defInt = clampIntensity(baseDef + 2)
				offInt = clampIntensity(baseOff - 1)
				if gs.TimeOnClock <= 600 && diff >= 2 && defSys == structs.DefensiveAggressiveForecheck {
					defSys = structs.DefensiveNeutralTrap
				}
			} else if diff <= -1 {
				// Trailing late: push offensive intensity and open up defensively
				offInt = clampIntensity(baseOff + 2)
				defInt = clampIntensity(baseDef - 1)
				if gs.TimeOnClock <= 600 && (defSys == structs.DefensiveCollapsing || defSys == structs.DefensiveBox) {
					defSys = structs.DefensiveAggressiveForecheck
				}
			}
		}
	}

	// 3. SpecialSituationSystem: switch to dedicated PP/PK system pairs during uneven-strength play
	if gs.IsPowerPlay && gs.PowerPlayTeamID != 0 {
		if ppOff, pkDef, ok := specialSituationSystems(gp.SpecialSituationSystem); ok {
			if myTeamID == gs.PowerPlayTeamID {
				offSys = ppOff
			} else {
				defSys = pkDef
			}
		}
	}

	return offSys, defSys, offInt, defInt
}

// GetSystemModifiersForZone returns the system modifiers for a specific zone and possession state
func GetSystemModifiersForZone(gs *GameState, isHomePossession bool, zone string) (structs.SystemModifiers, structs.SystemModifiers) {
	// Get gameplans from playbooks
	homePlaybook := gs.GetPlaybook(true)
	awayPlaybook := gs.GetPlaybook(false)

	homeOffensiveSystem, homeDefensiveSystem, homeOffensiveIntensity, homeDefensiveIntensity :=
		resolveEffectiveSystems(gs, homePlaybook.Gameplan, true)
	awayOffensiveSystem, awayDefensiveSystem, awayOffensiveIntensity, awayDefensiveIntensity :=
		resolveEffectiveSystems(gs, awayPlaybook.Gameplan, false)

	// Get modifiers based on possession
	var homeModifiers, awayModifiers structs.SystemModifiers

	if isHomePossession {
		// Home team is on offense, away team is on defense
		homeModifiers = structs.GetOffensiveSystemModifiers(homeOffensiveSystem, homeOffensiveIntensity)
		awayModifiers = structs.GetDefensiveSystemModifiers(awayDefensiveSystem, awayDefensiveIntensity)
	} else {
		// Away team is on offense, home team is on defense
		homeModifiers = structs.GetDefensiveSystemModifiers(homeDefensiveSystem, homeDefensiveIntensity)
		awayModifiers = structs.GetOffensiveSystemModifiers(awayOffensiveSystem, awayOffensiveIntensity)
	}

	return homeModifiers, awayModifiers
}

// GetZoneModifiersForEvent returns the specific zone modifiers for the current event
func GetZoneModifiersForEvent(modifiers structs.SystemModifiers, zone string, isHome bool) structs.ZoneModifiers {
	switch zone {
	case HomeGoal:
		if isHome {
			return modifiers.DefendingGoalZone // Home team defending their goal
		}
		return modifiers.AttackingGoalZone // Away team attacking home goal

	case HomeZone:
		if isHome {
			return modifiers.DefendingZone // Home team defending their zone
		}
		return modifiers.AttackingZone // Away team attacking home zone

	case NeutralZone:
		return modifiers.NeutralZone

	case AwayZone:
		if !isHome {
			return modifiers.DefendingZone // Away team defending their zone
		}
		return modifiers.AttackingZone // Home team attacking away zone

	case AwayGoal:
		if !isHome {
			return modifiers.DefendingGoalZone // Away team defending their goal
		}
		return modifiers.AttackingGoalZone // Home team attacking away goal
	}

	return structs.ZoneModifiers{} // No modifiers
}

func getPossessionZoneModifiers(gs *GameState) (structs.ZoneModifiers, structs.ZoneModifiers) {
	isHomePossession := gs.PuckCarrier.TeamID == uint16(gs.HomeTeamID)
	homeModifiers, awayModifiers := GetSystemModifiersForZone(gs, isHomePossession, gs.PuckLocation)
	if isHomePossession {
		return GetZoneModifiersForEvent(homeModifiers, gs.PuckLocation, true),
			GetZoneModifiersForEvent(awayModifiers, gs.PuckLocation, false)
	}
	return GetZoneModifiersForEvent(awayModifiers, gs.PuckLocation, false),
		GetZoneModifiersForEvent(homeModifiers, gs.PuckLocation, true)
}

func turnoverPressure(offense, defense structs.ZoneModifiers) int {
	return int(defense.TurnoverChance) - int(offense.TurnoverChance)
}

func defendingEffectiveIntensity(gs *GameState) uint8 {
	if gs == nil || gs.PuckCarrier == nil || gs.PuckCarrier.TeamID == 0 {
		return 5
	}
	defendingIsHome := gs.PuckCarrier.TeamID != uint16(gs.HomeTeamID)
	gp := gs.GetPlaybook(defendingIsHome).Gameplan
	_, _, _, defInt := resolveEffectiveSystems(gs, gp, defendingIsHome)
	if defInt == 0 {
		return 5
	}
	return defInt
}

func zonePenaltyWeight(gs *GameState) float64 {
	defInt := defendingEffectiveIntensity(gs)
	weight := 0.20
	if defInt > 5 {
		weight += float64(defInt-5) * 0.06
	}
	return weight
}

func lineFatigueMultiplier(ls LineStrategy) float64 {
	if ls.TotalStamina <= 0 {
		return 1.0
	}
	ratio := float64(ls.CurrentStamina) / float64(ls.TotalStamina)
	if ratio <= 0.10 {
		return 0.85
	}
	if ratio < 0.35 {
		return 0.92
	}
	return 1.0
}

func teamFatigueMultiplier(gs *GameState, isHome bool) float64 {
	fwd, hasFwd := safeGetLineStrategy(gs, isHome, 1)
	def, hasDef := safeGetLineStrategy(gs, isHome, 2)
	sum, count := 0.0, 0
	if hasFwd {
		sum += lineFatigueMultiplier(fwd)
		count++
	}
	if hasDef {
		sum += lineFatigueMultiplier(def)
		count++
	}
	if count == 0 {
		return 1.0
	}
	return sum / float64(count)
}

// ApplySystemModifiersToEventWeights adjusts event weights based on systems
func ApplySystemModifiersToEventWeights(gs *GameState, eventWeights *EventWeights) {
	isHomePossession := gs.PuckCarrier.TeamID == uint16(gs.HomeTeamID)
	homeMods, awayMods := GetSystemModifiersForZone(gs, isHomePossession, gs.PuckLocation)
	var offMods, defMods structs.SystemModifiers
	var zoneModifiers, defenderZoneModifiers structs.ZoneModifiers
	if isHomePossession {
		offMods, defMods = homeMods, awayMods
		zoneModifiers = GetZoneModifiersForEvent(homeMods, gs.PuckLocation, true)
		defenderZoneModifiers = GetZoneModifiersForEvent(awayMods, gs.PuckLocation, false)
	} else {
		offMods, defMods = awayMods, homeMods
		zoneModifiers = GetZoneModifiersForEvent(awayMods, gs.PuckLocation, false)
		defenderZoneModifiers = GetZoneModifiersForEvent(homeMods, gs.PuckLocation, true)
	}

	// Apply zone-specific bonuses to event weights.
	// Defensive PassBonus and AgilityBonus restrict opponent passing/skating lanes (subtracted from offense).
	if eventWeights.ShotWeight > 0 {
		eventWeights.ShotWeight = max(1, eventWeights.ShotWeight+int(zoneModifiers.ShotBonus))
	}
	if eventWeights.PassWeight > 0 {
		eventWeights.PassWeight = max(1, eventWeights.PassWeight+int(zoneModifiers.PassBonus)-int(defenderZoneModifiers.PassBonus))
	}
	if eventWeights.AgilityWeight > 0 {
		eventWeights.AgilityWeight = max(1, eventWeights.AgilityWeight+int(zoneModifiers.AgilityBonus)-int(defenderZoneModifiers.AgilityBonus))
	}

	eventWeights.StickCheckWeight = max(1, eventWeights.StickCheckWeight+
		int(defenderZoneModifiers.StickCheckBonus)+turnoverPressure(zoneModifiers, defenderZoneModifiers))
	eventWeights.BodyCheckWeight = max(1, eventWeights.BodyCheckWeight+int(defenderZoneModifiers.BodyCheckBonus))

	// Apply PowerPlayModifier / PenaltyKillModifier and structural 5-on-4 advantage during uneven-strength play.
	if gs.IsPowerPlay && gs.PowerPlayTeamID != 0 {
		if uint(gs.PuckCarrier.TeamID) == gs.PowerPlayTeamID {
			if eventWeights.ShotWeight > 0 {
				eventWeights.ShotWeight = max(1, eventWeights.ShotWeight+4+int(offMods.PowerPlayModifier))
			}
			if eventWeights.PassWeight > 0 {
				eventWeights.PassWeight = max(1, eventWeights.PassWeight+5+int(offMods.PowerPlayModifier))
			}
			eventWeights.StickCheckWeight = max(1, (eventWeights.StickCheckWeight*2)/3+int(defMods.PenaltyKillModifier))
			eventWeights.BodyCheckWeight = max(1, (eventWeights.BodyCheckWeight*2)/3)
		} else {
			// Shorthanded PK team carrying the puck faces 5 defenders vs 4 attackers.
			if eventWeights.ShotWeight > 0 {
				eventWeights.ShotWeight = max(1, (eventWeights.ShotWeight*2)/3)
			}
			if eventWeights.AgilityWeight > 0 {
				eventWeights.AgilityWeight = max(1, (eventWeights.AgilityWeight*3)/4)
			}
			eventWeights.StickCheckWeight = max(1, (eventWeights.StickCheckWeight*4)/3)
			eventWeights.BodyCheckWeight = max(1, (eventWeights.BodyCheckWeight*4)/3)
		}
	}

	// Apply shift fatigue penalties if active lines dip below 35% stamina (e.g. from high intensity).
	offFatigue := teamFatigueMultiplier(gs, isHomePossession)
	defFatigue := teamFatigueMultiplier(gs, !isHomePossession)
	if offFatigue < 1.0 {
		if eventWeights.ShotWeight > 0 {
			eventWeights.ShotWeight = max(1, int(float64(eventWeights.ShotWeight)*offFatigue))
		}
		if eventWeights.PassWeight > 0 {
			eventWeights.PassWeight = max(1, int(float64(eventWeights.PassWeight)*offFatigue))
		}
		if eventWeights.AgilityWeight > 0 {
			eventWeights.AgilityWeight = max(1, int(float64(eventWeights.AgilityWeight)*offFatigue))
		}
	}
	if defFatigue < 1.0 {
		eventWeights.StickCheckWeight = max(1, int(float64(eventWeights.StickCheckWeight)*defFatigue))
		eventWeights.BodyCheckWeight = max(1, int(float64(eventWeights.BodyCheckWeight)*defFatigue))
	}

	eventWeights.TotalWeight = eventWeights.ShotWeight + eventWeights.PassWeight + eventWeights.PassBackWeight +
		eventWeights.LongPassWeight + eventWeights.AgilityWeight +
		eventWeights.StickCheckWeight + eventWeights.BodyCheckWeight + 1
}

// GetSystemPlayerWeight calculates player selection weight based on system preferences
// Excludes goalies to preserve user choice in goalie selection
func GetSystemPlayerWeight(player *GamePlayer, modifiers structs.SystemModifiers, baseWeight float64) float64 {
	// Skip goalies - let users choose their preferred goalie style
	if player.Position == util.Goalie {
		return baseWeight
	}

	systemWeight := baseWeight

	// Apply archetype bonuses from the system for skaters only
	if archetypeBonus, exists := modifiers.ArchetypeWeights[player.Archetype]; exists {
		systemWeight += float64(archetypeBonus) * 0.1 // Scale the bonus appropriately

		// Apply position-specific validation and adjustments
		switch player.Position {
		case util.Center, util.Forward:
			// Valid forward archetypes get proper bonuses
			switch player.Archetype {
			case util.Offensive, util.Defensive:
				// Invalid archetype for forwards
				systemWeight -= 0.5 // Heavy penalty
			case util.Grinder:
				// Defensive forwards excel in certain systems
				systemWeight += 0.02
			}

		case util.Defender:
			// Valid defenseman archetypes get proper bonuses
			switch player.Archetype {
			case util.Grinder, util.Playmaker, util.Power, util.Sniper:
				// Invalid archetype for defensemen
				systemWeight -= 0.5 // Heavy penalty
			case util.Offensive:
				// Offensive defensemen get bonus
				systemWeight += 0.05
			case util.Defensive:
				// Defensive defensemen get bonus
				systemWeight += 0.05
			}
		}
	}

	return systemWeight
}

// ApplySystemAttributeModifiers applies system compatibility bonuses to player attributes
// Excludes goalies to preserve user choice in goalie selection
func ApplySystemAttributeModifiers(player *GamePlayer, offSystem structs.OffensiveSystemType, defSystem structs.DefensiveSystemType) {
	// Skip goalies - let users choose their preferred goalie style
	if player.Position == util.Goalie {
		return
	}

	modifier := structs.GetSystemAttributeModifier(offSystem, defSystem, player.Archetype, player.Position)

	if modifier != 1.0 {
		// Apply modifier to skater attributes only
		player.AgilityMod *= modifier
		player.StrengthMod *= modifier
		player.LongShotAccMod *= modifier
		player.LongShotPowerMod *= modifier
		player.CloseShotAccMod *= modifier
		player.CloseShotPowerMod *= modifier
		player.FaceoffMod *= modifier
		player.HandlingMod *= modifier
		player.PassMod *= modifier
		player.OneTimerMod *= modifier
		player.StickCheckMod *= modifier
		player.BodyCheckMod *= modifier
		player.ShotblockingMod *= modifier
	}
}

// EventWeights represents the calculated weights for different events in a zone
type EventWeights struct {
	ShotWeight       int
	PassWeight       int
	PassBackWeight   int
	LongPassWeight   int
	AgilityWeight    int
	StickCheckWeight int
	BodyCheckWeight  int
	TotalWeight      int
}

func guardOffensiveShotPassWeights(weights *EventWeights) {
	weights.PassWeight = max(weights.PassWeight, 8)
	weights.ShotWeight = max(1, min(weights.ShotWeight, 4*weights.PassWeight))
}

func calculateOffensiveEventWeights(gs *GameState) EventWeights {
	weights := CalculateEventWeights(gs)
	ApplySystemModifiersToEventWeights(gs, &weights)
	guardOffensiveShotPassWeights(&weights)
	return weights
}

// normalizeDefenseWeights scales stick check and body check so their sum always equals 30,
// preserving the user's ratio between the two while preventing negative or zero values from
// distorting the overall event probability distribution.
func normalizeDefenseWeights(stickRaw, bodyRaw int) (int, int) {
	const target = 30
	if stickRaw < 1 {
		stickRaw = 1
	}
	if bodyRaw < 1 {
		bodyRaw = 1
	}
	total := stickRaw + bodyRaw
	stick := stickRaw * target / total
	if stick < 1 {
		stick = 1
	}
	body := target - stick
	if body < 1 {
		body = 1
		stick = target - 1
	}
	return stick, body
}

// capOffensiveWeights scales offensive event weights proportionally only when
// line + individual player modifiers exceed the zone's UI allocation budget,
// preventing individual +10 sliders from diluting the normalized 30 defense budget.
func capOffensiveWeights(maxSum int, weights ...*int) {
	total := 0
	for _, w := range weights {
		total += *w
	}
	if total <= maxSum || maxSum <= 0 {
		return
	}
	for _, w := range weights {
		*w = max(1, (*w)*maxSum/total)
	}
}

func safeGetLineStrategy(gs *GameState, isHome bool, lineUpType int) (LineStrategy, bool) {
	pb := gs.GetPlaybook(isHome)
	switch lineUpType {
	case 1:
		if len(pb.Forwards) == 0 || pb.CurrentForwards < 0 || pb.CurrentForwards >= len(pb.Forwards) {
			return LineStrategy{}, false
		}
		return pb.Forwards[pb.CurrentForwards], true
	case 2:
		if len(pb.Defenders) == 0 || pb.CurrentDefenders < 0 || pb.CurrentDefenders >= len(pb.Defenders) {
			return LineStrategy{}, false
		}
		return pb.Defenders[pb.CurrentDefenders], true
	default:
		if len(pb.Goalies) == 0 || pb.CurrentGoalie < 0 || pb.CurrentGoalie >= len(pb.Goalies) {
			return LineStrategy{}, false
		}
		return pb.Goalies[pb.CurrentGoalie], true
	}
}

func selectAttackStrategy(gs *GameState, isHome bool, pc *GamePlayer, hasOffense func(structs.Allocations) bool) LineStrategy {
	fwd, _ := safeGetLineStrategy(gs, isHome, 1)
	if pc != nil && pc.Position == Defender {
		if def, ok := safeGetLineStrategy(gs, isHome, 2); ok && hasOffense(def.Allocations) {
			return def
		}
	}
	return fwd
}

// aggregateDefenseCheckWeights combines the defending Defender line, defending Forward line,
// and on-ice defending skaters' individual StickCheck/BodyCheck allocations before normalizing to 30.
func aggregateDefenseCheckWeights(gs *GameState, defendingIsHome bool, extract func(structs.Allocations) (int, int)) (int, int) {
	stickLine, bodyLine := 0, 0
	if defLine, ok := safeGetLineStrategy(gs, defendingIsHome, 2); ok {
		s, b := extract(defLine.Allocations)
		stickLine += s
		bodyLine += b
	}
	if fwdLine, ok := safeGetLineStrategy(gs, defendingIsHome, 1); ok {
		s, b := extract(fwdLine.Allocations)
		stickLine += s
		bodyLine += b
	}

	defendingTeamID := gs.AwayTeamID
	if defendingIsHome {
		defendingTeamID = gs.HomeTeamID
	}
	onIce := getFullPlayerListByTeamID(defendingTeamID, gs)
	if len(onIce) == 0 {
		return normalizeDefenseWeights(stickLine, bodyLine)
	}
	playerStickSum, playerBodySum := 0, 0
	for _, p := range onIce {
		if p == nil || p.IsOut {
			continue
		}
		s, b := extract(p.Allocations)
		playerStickSum += s
		playerBodySum += b
	}
	count := len(onIce)
	return normalizeDefenseWeights(stickLine*count+playerStickSum, bodyLine*count+playerBodySum)
}

// CalculateEventWeights computes the base event weights for the current situation
func CalculateEventWeights(gs *GameState) EventWeights {
	pc := gs.PuckCarrier
	isHome := pc.TeamID == uint16(gs.HomeTeamID)

	weights := EventWeights{}

	// Base weights from line + individual puck carrier allocations
	switch gs.PuckLocation {
	case HomeGoal, AwayGoal:
		if (gs.PuckLocation == HomeGoal && !isHome) || (gs.PuckLocation == AwayGoal && isHome) {
			// Offensive goal zone
			attackStrategy := selectAttackStrategy(gs, isHome, pc, func(a structs.Allocations) bool {
				return a.AGZShot > 0 || a.AGZPass > 0 || a.AGZPassBack > 0 || a.AGZAgility > 0
			})
			weights.ShotWeight = max(1, int(attackStrategy.AGZShot)+int(pc.AGZShot))
			weights.AgilityWeight = max(1, int(attackStrategy.AGZAgility)+int(pc.AGZAgility))
			weights.PassWeight = max(1, int(attackStrategy.AGZPass)+int(pc.AGZPass))
			weights.PassBackWeight = max(1, int(attackStrategy.AGZPassBack)+int(pc.AGZPassBack))
			capOffensiveWeights(60, &weights.ShotWeight, &weights.AgilityWeight, &weights.PassWeight, &weights.PassBackWeight)
			weights.StickCheckWeight, weights.BodyCheckWeight = aggregateDefenseCheckWeights(gs, !isHome, func(a structs.Allocations) (int, int) {
				return int(a.DGZStickCheck), int(a.DGZBodyCheck)
			})
		} else {
			// Defensive goal zone
			attackStrategy := selectAttackStrategy(gs, isHome, pc, func(a structs.Allocations) bool {
				return a.DGZAgility > 0 || a.DGZPass > 0 || a.DGZLongPass > 0
			})
			weights.AgilityWeight = max(1, int(attackStrategy.DGZAgility)+int(pc.DGZAgility))
			weights.PassWeight = max(1, int(attackStrategy.DGZPass)+int(pc.DGZPass))
			weights.LongPassWeight = max(1, int(attackStrategy.DGZLongPass)+int(pc.DGZLongPass))
			capOffensiveWeights(45, &weights.AgilityWeight, &weights.PassWeight, &weights.LongPassWeight)
			weights.StickCheckWeight, weights.BodyCheckWeight = aggregateDefenseCheckWeights(gs, !isHome, func(a structs.Allocations) (int, int) {
				return int(a.AGZStickCheck), int(a.AGZBodyCheck)
			})
		}

	case HomeZone, AwayZone:
		if (gs.PuckLocation == HomeZone && !isHome) || (gs.PuckLocation == AwayZone && isHome) {
			// Offensive zone
			attackStrategy := selectAttackStrategy(gs, isHome, pc, func(a structs.Allocations) bool {
				return a.AZShot > 0 || a.AZPass > 0 || a.AZLongPass > 0 || a.AZAgility > 0
			})
			weights.ShotWeight = max(1, int(attackStrategy.AZShot)+int(pc.AZShot)+int(gs.Momentum))
			weights.AgilityWeight = max(1, int(attackStrategy.AZAgility)+int(pc.AZAgility))
			weights.PassWeight = max(1, int(attackStrategy.AZPass)+int(pc.AZPass))
			weights.LongPassWeight = max(1, int(attackStrategy.AZLongPass)+int(pc.AZLongPass))
			capOffensiveWeights(60, &weights.ShotWeight, &weights.AgilityWeight, &weights.PassWeight, &weights.LongPassWeight)
			weights.StickCheckWeight, weights.BodyCheckWeight = aggregateDefenseCheckWeights(gs, !isHome, func(a structs.Allocations) (int, int) {
				return int(a.DZStickCheck), int(a.DZBodyCheck)
			})
		} else {
			// Defensive zone
			attackStrategy := selectAttackStrategy(gs, isHome, pc, func(a structs.Allocations) bool {
				return a.DZAgility > 0 || a.DZPass > 0
			})
			weights.AgilityWeight = max(1, int(attackStrategy.DZAgility)+int(pc.DZAgility))
			weights.PassWeight = max(1, int(attackStrategy.DZPass)+int(pc.DZPass))
			capOffensiveWeights(45, &weights.AgilityWeight, &weights.PassWeight)
			weights.StickCheckWeight, weights.BodyCheckWeight = aggregateDefenseCheckWeights(gs, !isHome, func(a structs.Allocations) (int, int) {
				return int(a.AZStickCheck), int(a.AZBodyCheck)
			})
		}

	case NeutralZone:
		attackStrategy := selectAttackStrategy(gs, isHome, pc, func(a structs.Allocations) bool {
			return a.NAgility > 0 || a.NPass > 0
		})
		weights.AgilityWeight = max(1, int(attackStrategy.NAgility)+int(pc.NAgility))
		weights.PassWeight = max(1, int(attackStrategy.NPass)+int(pc.NPass))
		capOffensiveWeights(30, &weights.AgilityWeight, &weights.PassWeight)
		weights.StickCheckWeight, weights.BodyCheckWeight = aggregateDefenseCheckWeights(gs, !isHome, func(a structs.Allocations) (int, int) {
			return int(a.NStickCheck), int(a.NBodyCheck)
		})
	}

	weights.TotalWeight = weights.ShotWeight + weights.PassWeight + weights.PassBackWeight +
		weights.LongPassWeight + weights.AgilityWeight +
		weights.StickCheckWeight + weights.BodyCheckWeight + 1 // +1 for penalty

	return weights
}
