package engine

import (
	util "github.com/CalebRose/SimHockey/_util"
	"github.com/CalebRose/SimHockey/structs"
)

type GameState struct {
	GameID                uint
	WeekID                uint
	Attendance            uint32
	HomeRinkAdvantage     float64
	HomeTeamID            uint
	HomeTeam              string
	HomeTeamCoach         string
	HomeStrategy          GamePlaybook
	HomeTeamStats         TeamStatDTO
	AwayTeamID            uint
	AwayTeam              string
	AwayTeamCoach         string
	AwayStrategy          GamePlaybook
	AwayTeamStats         TeamStatDTO
	FaceoffOnCenterIce    bool
	Period                uint8
	TimeOnClock           uint16
	SecondsConsumed       uint16
	IsOvertime            bool
	IsOvertimeShootout    bool
	HomeTeamScore         uint8
	AwayTeamScore         uint8
	HomeTeamShootoutScore uint8
	AwayTeamShootoutScore uint8
	HomeTeamWin           bool
	AwayTeamWin           bool
	TieGame               bool
	GameComplete          bool
	IsPowerPlay           bool
	PowerPlayTeamID       uint
	PowerPlayIDCount      uint
	ActivePowerPlays      []PowerPlayState
	Zones                 []string // Home Goal, Home Zone, Neutral Zone, Away Zone, Away Goal
	PuckLocation          string
	PuckState             string // Clear, Contested, Loose, Covered
	PuckCarrier           *GamePlayer
	AssistingPlayer       *GamePlayer
	ContestedPlayers      []*GamePlayer // Players involved in puck battle
	Momentum              float64
	ConsecutivePasses     uint8
	PossessingTeam        uint // Use the ID of the team
	IsCollegeGame         bool
	IsPlayoffGame         bool
	Collector             structs.PbPCollector
	ShotTelemetry         *ShotTelemetryCollector `json:"-"`
	InjuryLog             []Injury
	zeroPassShotStreaks   map[uint16]uint
	pendingGoalieDecision *goalieSaveDecision
	clutchActive           bool
	homeTrailingCompActive bool
	awayTrailingCompActive bool
	homeGoalScorers        []*GamePlayer
	awayGoalScorers        []*GamePlayer
}

type PowerPlayState struct {
	PowerPlayID     uint
	PowerPlayTeamID uint
	PenaltyInfo     Penalty
	PowerPlayTime   uint16
	PositionSlot    uint
}

// Todo -- Change powerplay structure to a list of Power Play Objects. Iterate over list and decrement over time.
// If a score is made, check list for who the powerplay team is and if they scored. Then return penalized player
// and remove powerplay item from list

func (gs *GameState) EnableStartedGameStat() {
	gs.HomeStrategy.EnableStartedGameStat()
	gs.AwayStrategy.EnableStartedGameStat()
}

func (gs *GameState) RecordPlay(play structs.PbP) {
	gs.Collector.AppendPlay(play)
}

func (gs *GameState) SetTime(isNewPeriod, isOvertime bool) {
	if isNewPeriod {
		handleNewPeriod(gs)
	} else {
		reduceTimeOnClock(gs)
		handleLineups(gs)
	}
	gs.SyncClutchState()
	gs.SecondsConsumed = 1
}

// isClutchSituation returns true during high-leverage moments:
// playoffs, overtime/shootout, or the final 10 minutes of Period 3 within 1 goal.
func (gs *GameState) isClutchSituation() bool {
	if gs.IsPlayoffGame || gs.IsOvertime || gs.IsOvertimeShootout {
		return true
	}
	if gs.Period == 3 && gs.TimeOnClock <= 600 {
		diff := int(gs.HomeTeamScore) - int(gs.AwayTeamScore)
		if diff >= -1 && diff <= 1 {
			return true
		}
	}
	return false
}

func clutchMultiplier(clutch int8) float64 {
	// Clutch values generated in GenerationManager are -1, 0, +1, +2 (5% per tier).
	mult := 1.0 + 0.05*float64(clutch)
	if mult < 0.85 {
		return 0.85
	}
	if mult > 1.15 {
		return 1.15
	}
	return mult
}

func trailingCompetitivenessMultiplier(competitiveness uint8) float64 {
	if competitiveness == 0 {
		return 1.0
	}
	// Competitiveness is 1..9 (5 = Average). When trailing, fierce/cutthroat players rally (+0.3% per point above 5, max +1.2%)
	// while lazy/slacker players sag (-0.3% per point below 5, min -1.2%).
	delta := float64(competitiveness) - 5.0
	if delta < -4.0 {
		delta = -4.0
	}
	if delta > 4.0 {
		delta = 4.0
	}
	return 1.0 + delta*0.003
}

// SyncClutchState activates or deactivates situational Clutch modifiers and trailing
// Competitiveness responses without stacking.
func (gs *GameState) SyncClutchState() {
	shouldBeActive := gs.isClutchSituation()
	if shouldBeActive != gs.clutchActive {
		apply := func(pb *GamePlaybook) {
			for _, p := range pb.RosterMap {
				if p == nil || p.Clutch == 0 {
					continue
				}
				mult := clutchMultiplier(p.Clutch)
				if !shouldBeActive {
					mult = 1.0 / mult
				}
				p.scaleAllModifiers(mult)
			}
		}
		apply(&gs.HomeStrategy)
		apply(&gs.AwayStrategy)
		gs.clutchActive = shouldBeActive
	}

	syncTrailing := func(pb *GamePlaybook, active *bool, isTrailing bool) {
		if isTrailing == *active {
			return
		}
		for _, p := range pb.RosterMap {
			if p == nil || p.Competitiveness == 0 || p.Competitiveness == 5 {
				continue
			}
			mult := trailingCompetitivenessMultiplier(p.Competitiveness)
			if !isTrailing {
				mult = 1.0 / mult
			}
			p.scaleAllModifiers(mult)
		}
		*active = isTrailing
	}
	syncTrailing(&gs.HomeStrategy, &gs.homeTrailingCompActive, gs.HomeTeamScore < gs.AwayTeamScore)
	syncTrailing(&gs.AwayStrategy, &gs.awayTrailingCompActive, gs.AwayTeamScore < gs.HomeTeamScore)
}

func handleNewPeriod(gs *GameState) {
	// Increment period
	gs.Period++

	// Determine if overtime or shootout
	if gs.Period > 3 && gs.HomeTeamScore == gs.AwayTeamScore {
		gs.IsOvertime = true
	} else if gs.Period > 3 && gs.HomeTeamScore != gs.AwayTeamScore {
		gs.GameComplete = true
	}
	if gs.Period > 4 && gs.HomeTeamScore == gs.AwayTeamScore && !gs.IsPlayoffGame {
		gs.IsOvertimeShootout = true
	}

	// Set time on clock
	if gs.IsOvertime && !gs.IsPlayoffGame {
		gs.TimeOnClock = OvertimePeriodTime
	} else {
		gs.TimeOnClock = RegularPeriodTime
	}
}

func reduceTimeOnClock(gs *GameState) {
	// Calculate remaining time
	if gs.TimeOnClock > 0 {
		diff := int(gs.TimeOnClock) - int(gs.SecondsConsumed)
		if diff < 0 {
			gs.TimeOnClock = 0
		} else {
			gs.TimeOnClock -= gs.SecondsConsumed
		}
	}
	if len(gs.ActivePowerPlays) > 0 {
		for i := len(gs.ActivePowerPlays) - 1; i >= 0; i-- {
			if gs.ActivePowerPlays[i].PowerPlayTime > 0 {
				// Decrement
				newTime := int(gs.ActivePowerPlays[i].PowerPlayTime) - int(gs.SecondsConsumed)
				if newTime <= 0 {
					gs.ActivePowerPlays[i].PowerPlayTime = 0
					gs.TurnOffPowerPlay(gs.ActivePowerPlays[i])
				} else {
					gs.ActivePowerPlays[i].PowerPlayTime = uint16(newTime)
				}
			}
		}
	}

	// Ensure time doesn't overflow
	if gs.TimeOnClock > MaxTimeOnClock {
		gs.TimeOnClock = 0
	}
}

func handleLineups(gs *GameState) {
	_, _, homeOffInt, homeDefInt := resolveEffectiveSystems(gs, gs.HomeStrategy.Gameplan, true)
	_, _, awayOffInt, awayDefInt := resolveEffectiveSystems(gs, gs.AwayStrategy.Gameplan, false)
	gs.HomeStrategy.HandleLineupsWithIntensity(int(gs.SecondsConsumed), gs.IsPowerPlay, homeOffInt, homeDefInt)
	gs.AwayStrategy.HandleLineupsWithIntensity(int(gs.SecondsConsumed), gs.IsPowerPlay, awayOffInt, awayDefInt)
}

func (gs *GameState) SetSecondsConsumed(seconds uint16) {
	gs.SecondsConsumed += seconds
}

func (gs *GameState) SetPowerPlay(duration, teamID int, penalty Penalty) {
	var slot uint
	if uint(teamID) == gs.HomeTeamID {
		slot = gs.AwayStrategy.getPlayerPositionEnum(penalty.PenalizedPlayerID, penalty.PenalizedPlayerPosition)
	} else {
		slot = gs.HomeStrategy.getPlayerPositionEnum(penalty.PenalizedPlayerID, penalty.PenalizedPlayerPosition)
	}
	gs.SetPowerPlayWithSlot(duration, teamID, penalty, slot)
}

func (gs *GameState) SetPowerPlayWithSlot(duration, teamID int, penalty Penalty, positionSlot uint) {
	gs.ResetMomentum()
	id := gs.PowerPlayIDCount
	gs.PowerPlayIDCount++
	pp := PowerPlayState{
		PowerPlayID:     id,
		PowerPlayTime:   uint16(duration),
		PowerPlayTeamID: uint(teamID),
		PenaltyInfo:     penalty,
		PositionSlot:    positionSlot,
	}
	gs.ActivePowerPlays = append(gs.ActivePowerPlays, pp)
	gs.recalculatePowerPlayState()
}

func (gs *GameState) recalculatePowerPlayState() {
	homePPs, awayPPs := 0, 0
	for _, pp := range gs.ActivePowerPlays {
		if pp.PowerPlayTeamID == gs.HomeTeamID {
			homePPs++
		} else if pp.PowerPlayTeamID == gs.AwayTeamID {
			awayPPs++
		}
	}
	gs.IsPowerPlay = len(gs.ActivePowerPlays) > 0
	switch {
	case homePPs > awayPPs:
		gs.PowerPlayTeamID = gs.HomeTeamID
	case awayPPs > homePPs:
		gs.PowerPlayTeamID = gs.AwayTeamID
	default:
		gs.PowerPlayTeamID = 0
	}
}

func (gs *GameState) TurnOffPowerPlay(powerPlay PowerPlayState) {
	homePowerPlay := gs.HomeTeamID == powerPlay.PowerPlayTeamID
	if homePowerPlay {
		gs.AwayStrategy.ReturnPlayerFromPowerPlayWithSlot(powerPlay.PenaltyInfo.PenalizedPlayerID, powerPlay.PenaltyInfo.PenalizedPlayerPosition, powerPlay.PositionSlot)
	} else {
		gs.HomeStrategy.ReturnPlayerFromPowerPlayWithSlot(powerPlay.PenaltyInfo.PenalizedPlayerID, powerPlay.PenaltyInfo.PenalizedPlayerPosition, powerPlay.PositionSlot)
	}
	gs.FilterActivePowerPlayList(powerPlay.PowerPlayID)
	gs.recalculatePowerPlayState()
}

func (gs *GameState) FilterActivePowerPlayList(powerPlayID uint) {
	activeList := []PowerPlayState{}
	for _, pp := range gs.ActivePowerPlays {
		if pp.PowerPlayID != powerPlayID {
			activeList = append(activeList, pp)
		}
	}
	gs.ActivePowerPlays = activeList
}

func (gs *GameState) SetNewZone(zone string) {
	gs.PuckLocation = zone
}

func (gs *GameState) SetFaceoffOnCenterIce(check bool) {
	gs.FaceoffOnCenterIce = check
}

func (gs *GameState) AddMomentum(bonus float64) {
	gs.Momentum += bonus
}

func (gs *GameState) SetPuckBearer(player *GamePlayer, isLongerPass, isPass bool) {
	gs.pendingGoalieDecision = nil
	// Set puck state based on context
	if player.ID == 0 {
		gs.PuckState = PuckStateLoose
		gs.ContestedPlayers = []*GamePlayer{}
		gs.ResetMomentum()
		gs.ConsecutivePasses = 0
		gs.AssistingPlayer = &GamePlayer{}
	} else {
		gs.PuckState = PuckStateClear
		gs.ContestedPlayers = []*GamePlayer{}
	}

	if player.ID > 0 && gs.PuckCarrier != nil && gs.PuckCarrier.ID > 0 {
		if gs.PuckCarrier.TeamID != player.TeamID {
			gs.ResetMomentum()
			gs.ConsecutivePasses = 0
			gs.AssistingPlayer = &GamePlayer{}
		} else if isPass && gs.PuckCarrier.ID != player.ID {
			delete(gs.zeroPassShotStreaks, player.TeamID)
			gs.Momentum += gs.GetMomentumBonus()
			gameplan := gs.GetPlaybook(isHomeTeam(uint(player.TeamID), gs.HomeTeamID)).Gameplan
			switch structs.OffensiveSystemType(gameplan.OffensiveSystem) {
			case structs.OffensiveCycleGame, structs.OffensiveUmbrella, structs.OffensiveEastWestMotion:
				gs.Momentum += 0.03 * float64(gameplan.OffensiveIntensity) / 5
			}
			if isLongerPass {
				gs.Momentum += .05
			}
			gs.AssistingPlayer = gs.PuckCarrier
			if gs.ConsecutivePasses < ^uint8(0) {
				gs.ConsecutivePasses++
			}
		} else if gs.PuckCarrier.ID != player.ID {
			gs.AssistingPlayer = &GamePlayer{}
		}
	}
	gs.PuckCarrier = player
	gs.PossessingTeam = uint(player.TeamID)
}

func (gs *GameState) GetMomentumBonus() float64 {
	floor := 0.17
	ceiling := gs.PuckCarrier.PassMod / 5
	if floor > ceiling {
		temp := floor
		floor = ceiling
		ceiling = temp
	}

	return util.GenerateFloatFromRange(floor, ceiling)
}

func (gs *GameState) GetConsecutivePassingBonus() uint8 {
	return uint8(min(gs.ConsecutivePasses, 4))
}

func (gs *GameState) TriggerBreakaway() {
	gs.Momentum += 1.75
}

func (gs *GameState) ResetMomentum() {
	gs.Momentum = initialMomentum
}

func (gs *GameState) GetCenter(isHome bool) *GamePlayer {
	var s GamePlaybook
	if isHome {
		s = gs.HomeStrategy
	} else {
		s = gs.AwayStrategy
	}

	var currentLineup []*GamePlayer
	if len(s.Forwards) > 0 {
		currentLineup = s.Forwards[s.CurrentForwards].Players
	}

	// Respect the coach's explicitly assigned CenterID slot (index 0) first if available.
	if len(currentLineup) > 0 && currentLineup[0] != nil &&
		currentLineup[0].ID != 0 && !currentLineup[0].IsOut && !currentLineup[0].IsInjured {
		return currentLineup[0]
	}

	player := GetGamePlayerByPosition(currentLineup, Center)
	if player.ID == 0 || player.IsOut || player.IsInjured {
		player = GetGamePlayerByPosition(currentLineup, Forward)
	}
	// Fall back to active defensemen if all active forwards are penalized/out.
	if (player.ID == 0 || player.IsOut || player.IsInjured) && len(s.Defenders) > 0 {
		player = GetGamePlayerByPosition(s.Defenders[s.CurrentDefenders].Players, Defender)
	}
	// Ultimate fallback: any available skater across all forward/defender lines.
	if player.ID == 0 || player.IsOut || player.IsInjured {
		for _, line := range s.Forwards {
			for _, p := range line.Players {
				if p != nil && p.ID != 0 && !p.IsOut && !p.IsInjured {
					return p
				}
			}
		}
		for _, line := range s.Defenders {
			for _, p := range line.Players {
				if p != nil && p.ID != 0 && !p.IsOut && !p.IsInjured {
					return p
				}
			}
		}
	}
	return player
}

func (gs *GameState) IncrementShootoutScore(isHome bool) {
	if isHome {
		gs.HomeTeamShootoutScore += 1
	} else {
		gs.AwayTeamShootoutScore += 1
	}
}

func (gs *GameState) CalculateWinner() {
	if gs.GameComplete {
		return
	}
	gs.GameComplete = true
	homeGoalie := activeGoalie(gs.HomeStrategy)
	awayGoalie := activeGoalie(gs.AwayStrategy)
	if (gs.HomeTeamScore > gs.AwayTeamScore) || (gs.HomeTeamShootoutScore > gs.AwayTeamShootoutScore) {
		gs.HomeTeamWin = true
		if homeGoalie != nil {
			homeGoalie.Stats.AddGameResult(true)
			if gs.AwayTeamScore == 0 && !gs.IsOvertimeShootout {
				homeGoalie.AddShutout()
				gs.HomeTeamStats.AddShutout()
			}
		}
		if awayGoalie != nil {
			awayGoalie.AddGoalieStat(2, gs.IsOvertime)
		}
		// Credit Game-Winning Goal (non-shootout wins only)
		if !gs.IsOvertimeShootout {
			gwgIdx := int(gs.AwayTeamScore)
			if gwgIdx >= 0 && gwgIdx < len(gs.homeGoalScorers) && gs.homeGoalScorers[gwgIdx] != nil {
				gs.homeGoalScorers[gwgIdx].Stats.GameWinningGoals++
			}
		}
	} else if (gs.AwayTeamScore > gs.HomeTeamScore) || gs.AwayTeamShootoutScore > gs.HomeTeamShootoutScore {
		gs.AwayTeamWin = true
		if awayGoalie != nil {
			awayGoalie.Stats.AddGameResult(true)
			if gs.HomeTeamScore == 0 && !gs.IsOvertimeShootout {
				awayGoalie.AddShutout()
				gs.AwayTeamStats.AddShutout()
			}
		}
		if homeGoalie != nil {
			homeGoalie.AddGoalieStat(2, gs.IsOvertime)
		}
		// Credit Game-Winning Goal (non-shootout wins only)
		if !gs.IsOvertimeShootout {
			gwgIdx := int(gs.HomeTeamScore)
			if gwgIdx >= 0 && gwgIdx < len(gs.awayGoalScorers) && gs.awayGoalScorers[gwgIdx] != nil {
				gs.awayGoalScorers[gwgIdx].Stats.GameWinningGoals++
			}
		}
	} else {
		gs.TieGame = true
	}
}

func activeGoalie(gp GamePlaybook) *GamePlayer {
	if len(gp.Goalies) == 0 || gp.CurrentGoalie < 0 || gp.CurrentGoalie >= len(gp.Goalies) {
		return nil
	}
	if len(gp.Goalies[gp.CurrentGoalie].Players) == 0 {
		return nil
	}
	return gp.Goalies[gp.CurrentGoalie].Players[0]
}

func (gs *GameState) IncrementScore(isHome bool) {
	scoringTeamID := uint(gs.PuckCarrier.TeamID)
	isEvenStrength := !gs.IsPowerPlay || gs.PowerPlayTeamID == 0
	isPowerPlayGoal := gs.IsPowerPlay && gs.PowerPlayTeamID != 0 && gs.PowerPlayTeamID == scoringTeamID
	isShorthandedGoal := gs.IsPowerPlay && gs.PowerPlayTeamID != 0 && gs.PowerPlayTeamID != scoringTeamID
	if isHome {
		gs.HomeTeamScore += 1
		gs.homeGoalScorers = append(gs.homeGoalScorers, gs.PuckCarrier)
		gs.HomeTeamStats.AddShot(true, isEvenStrength, isPowerPlayGoal, isShorthandedGoal, gs.Period > 3, gs.Period)
		gs.AwayTeamStats.AddShotAgainst(true)
	} else {
		gs.AwayTeamScore += 1
		gs.awayGoalScorers = append(gs.awayGoalScorers, gs.PuckCarrier)
		gs.AwayTeamStats.AddShot(true, isEvenStrength, isPowerPlayGoal, isShorthandedGoal, gs.Period > 3, gs.Period)
		gs.HomeTeamStats.AddShotAgainst(true)
	}
	gs.PuckCarrier.AddShot(true, isEvenStrength, isPowerPlayGoal, isShorthandedGoal, gs.Period > 3)
	if gs.AssistingPlayer.ID > 0 {
		gs.AssistingPlayer.Stats.AddAssist(isEvenStrength, isPowerPlayGoal, isShorthandedGoal)
	}
	// In hockey, Plus/Minus applies to even-strength and shorthanded goals (not power-play goals).
	if !isPowerPlayGoal {
		gs.HomeStrategy.HandlePlusMinus(isHome, gs.PuckCarrier.ID, gs.AssistingPlayer.ID)
		gs.AwayStrategy.HandlePlusMinus(!isHome, gs.PuckCarrier.ID, gs.AssistingPlayer.ID)
	}
	gs.SetFaceoffOnCenterIce(true)
	gs.SetNewZone(NeutralZone)
	gs.SetPuckBearer(&GamePlayer{}, false, false)
	if isPowerPlayGoal {
		for _, pp := range gs.ActivePowerPlays {
			if ((isHome && pp.PowerPlayTeamID == gs.HomeTeamID) ||
				(!isHome && pp.PowerPlayTeamID == gs.AwayTeamID)) &&
				pp.PenaltyInfo.Severity == MinorPenalty {
				gs.TurnOffPowerPlay(pp)
				break
			}
		}
	}
	if gs.IsOvertime {
		gs.TimeOnClock = 0
	}
	gs.SyncClutchState()
}

func (gs *GameState) AddShots(isHome bool) {
	if isHome {
		gs.HomeTeamStats.AddShot(false, false, false, false, false, 0)
		gs.AwayTeamStats.AddShotAgainst(false)
	} else {
		gs.AwayTeamStats.AddShot(false, false, false, false, false, 0)
		gs.HomeTeamStats.AddShotAgainst(false)
	}
}

func (gs *GameState) GetPlaybook(isHome bool) GamePlaybook {
	if isHome {
		return gs.HomeStrategy
	}
	return gs.AwayStrategy
}

func (gs *GameState) GetLineStrategy(isHome bool, lineUpType int) LineStrategy {
	pb := GamePlaybook{}
	if isHome {
		pb = gs.HomeStrategy
	} else {
		pb = gs.AwayStrategy
	}
	if lineUpType == 1 {
		return pb.Forwards[pb.CurrentForwards]
	}
	if lineUpType == 2 {
		return pb.Defenders[pb.CurrentDefenders]
	}
	return pb.Goalies[pb.CurrentGoalie]
}

func GetGamePlayerByPosition(currentLineup []*GamePlayer, pos string) *GamePlayer {
	for _, p := range currentLineup {
		if p.Position != pos || p.IsOut {
			continue
		}
		return p
	}
	return &GamePlayer{}
}

func (gs *GameState) GetLineupType(isHome bool) int {
	if isHome {
		return gs.HomeStrategy.GetLineupType()
	}
	return gs.AwayStrategy.GetLineupType()
}

func (gs *GameState) RemovePlayerFromLine(isHome bool, playerID uint) {
	if isHome {
		gs.HomeStrategy.filterOutPlayer(playerID)
	} else {
		gs.AwayStrategy.filterOutPlayer(playerID)
	}
}

func (gs *GameState) LogInjury(inj Injury) {
	gs.InjuryLog = append(gs.InjuryLog, inj)
}

type GamePlaybook struct {
	Forwards                    []LineStrategy
	Defenders                   []LineStrategy
	CurrentForwards             int
	CurrentDefenders            int
	Goalies                     []LineStrategy
	CurrentGoalie               int
	MinForwardStaminaThreshold  int
	MinDefenderStaminaThreshold int
	BenchPlayers                []*GamePlayer
	InjuredPlayers              []*GamePlayer
	CenterOut                   bool
	Forward1Out                 bool
	Forward2Out                 bool
	Defender1Out                bool
	Defender2Out                bool
	centerOutCount              int
	forward1OutCount            int
	forward2OutCount            int
	defender1OutCount           int
	defender2OutCount           int
	ForwardShiftTimer           int
	DefenderShiftTimer          int
	ForwardShiftLimit           int
	DefenderShiftLimit          int
	ShootoutLineUp              structs.ShootoutPlayerIDs
	RosterMap                   map[uint]*GamePlayer

	// System Information
	Gameplan structs.BaseGameplan
}

func (gp *GamePlaybook) AddPlayerToInjuredPlayerList(player *GamePlayer) {
	if player == nil || player.ID == 0 {
		return
	}
	for _, existing := range gp.InjuredPlayers {
		if existing != nil && existing.ID == player.ID {
			return
		}
	}
	gp.InjuredPlayers = append(gp.InjuredPlayers, player)
}

func (gp *GamePlaybook) ActivatePowerPlayer(playerID uint, position string) uint {
	slot := gp.getPlayerPositionEnum(playerID, position)
	gp.applyPositionSlotDelta(slot, 1)
	return slot
}

func (gp *GamePlaybook) ReturnPlayerFromPowerPlay(powerPlayID uint, powerPlayPostion string) {
	slot := gp.getPlayerPositionEnum(powerPlayID, powerPlayPostion)
	gp.ReturnPlayerFromPowerPlayWithSlot(powerPlayID, powerPlayPostion, slot)
}

func (gp *GamePlaybook) ReturnPlayerFromPowerPlayWithSlot(powerPlayID uint, powerPlayPostion string, slot uint) {
	// Iterate through forwards and defenders to find the penalized player and return them in play
	switch powerPlayPostion {
	case Center, Forward:
		for i := range gp.Forwards {
			gp.Forwards[i].ReturnPlayerFromPowerPlay(powerPlayID)
		}
	case Defender:
		for i := range gp.Defenders {
			gp.Defenders[i].ReturnPlayerFromPowerPlay(powerPlayID)
		}
	default:
		// Fallback: scan all lines if position wasn't populated
		for i := range gp.Forwards {
			gp.Forwards[i].ReturnPlayerFromPowerPlay(powerPlayID)
		}
		for i := range gp.Defenders {
			gp.Defenders[i].ReturnPlayerFromPowerPlay(powerPlayID)
		}
	}
	if slot == 0 {
		slot = gp.getPlayerPositionEnum(powerPlayID, powerPlayPostion)
	}
	gp.applyPositionSlotDelta(slot, -1)
}

func (gp *GamePlaybook) HandlePositionToggle(playerID uint, position string, isOut bool) {
	enum := gp.getPlayerPositionEnum(playerID, position)
	if isOut {
		gp.applyPositionSlotDelta(enum, 1)
	} else {
		gp.applyPositionSlotDelta(enum, -1)
	}
}

func (gp *GamePlaybook) applyPositionSlotDelta(enum uint, delta int) {
	adjust := func(count *int, flag *bool) {
		*count += delta
		if *count < 0 {
			*count = 0
		}
		*flag = *count > 0
	}
	switch enum {
	case 1:
		adjust(&gp.centerOutCount, &gp.CenterOut)
	case 2:
		adjust(&gp.forward1OutCount, &gp.Forward1Out)
	case 3:
		adjust(&gp.forward2OutCount, &gp.Forward2Out)
	case 4:
		adjust(&gp.defender1OutCount, &gp.Defender1Out)
	case 5:
		adjust(&gp.defender2OutCount, &gp.Defender2Out)
	}
}

func (gp *GamePlaybook) HandlePlusMinus(isScore bool, puckBearerID, assistingPlayerID uint) {
	forwards := gp.Forwards[gp.CurrentForwards]
	for _, p := range forwards.Players {
		// Goal scorer already received +1 in AddGoal; primary assister did not, so include them.
		if p.ID == puckBearerID {
			continue
		}
		p.Stats.AdjustPlusMinus(isScore)
	}
	defenders := gp.Defenders[gp.CurrentDefenders]
	for _, p := range defenders.Players {
		if p.ID == puckBearerID {
			continue
		}
		p.Stats.AdjustPlusMinus(isScore)
	}
}

func (gp *GamePlaybook) GetLineupType() int {
	currentForwards := gp.Forwards[gp.CurrentForwards]
	currentDefenders := gp.Defenders[gp.CurrentDefenders]
	if len(currentForwards.Players) < 3 {
		return 1
	}
	if len(currentDefenders.Players) < 2 {
		return 2
	}
	return 0
}

func (gp *GamePlaybook) filterOutPlayer(playerID uint) {
	// Scan all forward lines (not just CurrentForwards) so a player removed after a shift change is still replaced.
	for i := range gp.Forwards {
		if playerIDInLineup(playerID, gp.Forwards[i].Players) {
			gp.Forwards[i].Players = gp.handleLineReplacementAt(
				i, gp.Forwards[i].Players, playerID, 3, 1, Forward)
			return
		}
	}

	// Scan all defender lines
	for i := range gp.Defenders {
		if playerIDInLineup(playerID, gp.Defenders[i].Players) {
			gp.Defenders[i].Players = gp.handleLineReplacementAt(
				i, gp.Defenders[i].Players, playerID, 2, 2, Defender)
			return
		}
	}

	// Scan all goalie lines
	for i := range gp.Goalies {
		if playerIDInLineup(playerID, gp.Goalies[i].Players) {
			gp.Goalies[i].Players = gp.handleLineReplacementAt(
				i, gp.Goalies[i].Players, playerID, 1, 3, Goalie)
			return
		}
	}
}

func (gp *GamePlaybook) getPlayerPositionEnum(playerID uint, position string) uint {
	// Return an enum (1 == C, 2 == F1, 3 == F2, 4 == D1, 5 == D2) indicating which slot to shut off during a power play.
	// Search ALL lines (not just the currently active line) so penalty expirations after line rotations still resolve.
	for _, line := range gp.Forwards {
		for idx, p := range line.Players {
			if p != nil && p.ID == playerID {
				return 1 + uint(idx)
			}
		}
	}
	for _, line := range gp.Defenders {
		for idx, p := range line.Players {
			if p != nil && p.ID == playerID {
				return 4 + uint(idx)
			}
		}
	}
	if position == Center {
		return 1
	}
	return 0
}

func (gp *GamePlaybook) handleLineReplacement(players []*GamePlayer, playerID, requiredCount, lineType uint, replacePos string) []*GamePlayer {
	lineIdx := 0
	switch lineType {
	case 1:
		lineIdx = gp.CurrentForwards
	case 2:
		lineIdx = gp.CurrentDefenders
	case 3:
		lineIdx = gp.CurrentGoalie
	}
	return gp.handleLineReplacementAt(lineIdx, players, playerID, requiredCount, lineType, replacePos)
}

func (gp *GamePlaybook) handleLineReplacementAt(lineIdx int, players []*GamePlayer, playerID, requiredCount, lineType uint, replacePos string) []*GamePlayer {
	filteredPlayers, queue := filterOutPlayerFromLineup(players, playerID, lineType)

	for len(filteredPlayers) < int(requiredCount) {
		var replacement *GamePlayer

		// Check if a substitution ID exists for the current queue player
		if queue.SubstitutionID > 0 {
			nextIdx := lineIdx + 1
			var nextLine []*GamePlayer
			switch lineType {
			case 1:
				if nextIdx < len(gp.Forwards) {
					nextLine = gp.Forwards[nextIdx].Players
				}
			case 2:
				if nextIdx < len(gp.Defenders) {
					nextLine = gp.Defenders[nextIdx].Players
				}
			}
			subQueue := GetPlayerFromLine(queue.SubstitutionID, nextLine)
			if subQueue.Player != nil && subQueue.Player.ID > 0 && !subQueue.Player.IsInjured && !subQueue.Player.IsOut && !playerIDInLineup(subQueue.Player.ID, filteredPlayers) {
				// Promote the designated substitute and cascade replacement on the lower line so they are never duplicated across two lines.
				replacement = subQueue.Player
				switch lineType {
				case 1:
					gp.Forwards[nextIdx].Players = gp.handleLineReplacementAt(nextIdx, gp.Forwards[nextIdx].Players, replacement.ID, requiredCount, lineType, replacePos)
				case 2:
					gp.Defenders[nextIdx].Players = gp.handleLineReplacementAt(nextIdx, gp.Defenders[nextIdx].Players, replacement.ID, requiredCount, lineType, replacePos)
				}
				queue = subQueue
			} else {
				// Designated substitute is unavailable; fall back to the bench
				queue.SubstitutionID = 0
				replacement, gp.BenchPlayers = popPlayerFromBench(gp.BenchPlayers, replacePos)
			}
		} else {
			// Use a player from the bench
			replacement, gp.BenchPlayers = popPlayerFromBench(gp.BenchPlayers, replacePos)
		}

		// Add replacement player to the lineup
		filteredPlayers = append(filteredPlayers, replacement)
	}

	return filteredPlayers
}

// ScrubInjuredPlayersFromLineups sweeps all lineups before game start and
// removes any players who are already injured, replacing them from the bench.
func (gp *GamePlaybook) ScrubInjuredPlayersFromLineups() {
	// Sweep all forward lines
	for i := range gp.Forwards {
		for _, pid := range collectInjuredIDs(gp.Forwards[i].Players) {
			if player, ok := gp.RosterMap[pid]; ok {
				gp.AddPlayerToInjuredPlayerList(player)
			}
			gp.Forwards[i].Players = gp.handleLineReplacementAt(
				i, gp.Forwards[i].Players, pid, 3, 1, Forward)
		}
	}

	// Sweep all defender lines
	for i := range gp.Defenders {
		for _, pid := range collectInjuredIDs(gp.Defenders[i].Players) {
			if player, ok := gp.RosterMap[pid]; ok {
				gp.AddPlayerToInjuredPlayerList(player)
			}
			gp.Defenders[i].Players = gp.handleLineReplacementAt(
				i, gp.Defenders[i].Players, pid, 2, 2, Defender)
		}
	}

	// Sweep all goalie lines
	for i := range gp.Goalies {
		for _, pid := range collectInjuredIDs(gp.Goalies[i].Players) {
			if player, ok := gp.RosterMap[pid]; ok {
				gp.AddPlayerToInjuredPlayerList(player)
			}
			gp.Goalies[i].Players = gp.handleLineReplacementAt(
				i, gp.Goalies[i].Players, pid, 1, 3, Goalie)
		}
	}
}

func collectInjuredIDs(players []*GamePlayer) []uint {
	ids := []uint{}
	for _, p := range players {
		if p.IsInjured {
			ids = append(ids, p.ID)
		}
	}
	return ids
}

func (gp *GamePlaybook) InitializeStamina() {
	for idx := range gp.Forwards {
		gp.Forwards[idx].InitializeBoostedStamina(false)
	}

	for idx := range gp.Defenders {
		gp.Defenders[idx].InitializeBoostedStamina(false)
	}

	for idx := range gp.Goalies {
		gp.Goalies[idx].InitializeBoostedStamina(true)
	}
}

func (gp *GamePlaybook) HandleLineups(secondsConsumed int, isPowerPlay bool) {
	gp.HandleLineupsWithIntensity(secondsConsumed, isPowerPlay, 5, 5)
}

func (gp *GamePlaybook) HandleLineupsWithIntensity(secondsConsumed int, isPowerPlay bool, offInt, defInt uint8) {
	gp.ForwardShiftTimer += secondsConsumed
	gp.DefenderShiftTimer += secondsConsumed

	if offInt == 0 {
		offInt = 5
	}
	if defInt == 0 {
		defInt = 5
	}
	fwdInt := uint8((int(offInt)*2 + int(defInt) + 1) / 3)
	defLineInt := uint8((int(defInt)*2 + int(offInt) + 1) / 3)

	for idx := range gp.Forwards {
		if idx == gp.CurrentForwards {
			gp.Forwards[idx].DecrementStaminaForIntensity(fwdInt)
			gp.Forwards[idx].HandleTimeOnIce(secondsConsumed)
		} else {
			gp.Forwards[idx].RecoverStaminaOffRink()
		}
	}

	for idx := range gp.Defenders {
		if idx == gp.CurrentDefenders {
			gp.Defenders[idx].DecrementStaminaForIntensity(defLineInt)
			gp.Defenders[idx].HandleTimeOnIce(secondsConsumed)
		} else {
			gp.Defenders[idx].RecoverStaminaOffRink()
		}
	}

	for idx := range gp.Goalies {
		if idx == gp.CurrentGoalie {
			gp.Goalies[idx].DecrementStamina()
			gp.Goalies[idx].HandleTimeOnIce(secondsConsumed)
		} else {
			gp.Goalies[idx].RecoverStaminaOffRink()
		}
	}

	gp.CheckAndRotateLineup()
}

func (gp *GamePlaybook) CheckAndRotateLineup() {
	if gp.Forwards[gp.CurrentForwards].CurrentStamina < gp.MinForwardStaminaThreshold || gp.ForwardShiftTimer >= gp.ForwardShiftLimit {
		gp.CurrentForwards = (gp.CurrentForwards + 1) % len(gp.Forwards)
		gp.ForwardShiftTimer = 0
	}
	if gp.Defenders[gp.CurrentDefenders].CurrentStamina < gp.MinDefenderStaminaThreshold || gp.DefenderShiftTimer >= gp.DefenderShiftLimit {
		gp.CurrentDefenders = (gp.CurrentDefenders + 1) % len(gp.Defenders)
		gp.DefenderShiftTimer = 0
	}
	// Goalies do not swap unless overtime
	if float64(gp.Goalies[gp.CurrentGoalie].CurrentStamina) < float64(gp.Goalies[gp.CurrentGoalie].TotalStamina)*(0.1) {
		gp.CurrentGoalie = (gp.CurrentGoalie + 1) % len(gp.Goalies)
	}
}

func (gp *GamePlaybook) getNextLine(lineType uint) []*GamePlayer {
	switch lineType {
	case 1:
		for i := gp.CurrentForwards + 1; i < len(gp.Forwards); i++ {
			return gp.Forwards[i].Players
		}
	case 2:
		for i := gp.CurrentDefenders + 1; i < len(gp.Defenders); i++ {
			return gp.Defenders[i].Players
		}
	}
	return []*GamePlayer{}
}

func (gp *GamePlaybook) EnableStartedGameStat() {
	gp.Forwards[0].EnableStartedGameStat()
	gp.Defenders[0].EnableStartedGameStat()
	gp.Goalies[0].EnableStartedGameStat()
}

type LineStrategy struct {
	structs.Allocations
	GoalieCounterPreference uint8
	Players                 []*GamePlayer
	CenterID                uint
	Forward1ID              uint
	Forward2ID              uint
	Defender1ID             uint
	Defender2ID             uint
	TotalStamina            int
	CurrentStamina          int
	Threshold               int
	staminaDrainCarry       float64
}

func (ls *LineStrategy) ReturnPlayerFromPowerPlay(playerID uint) {
	for _, p := range ls.Players {
		if p == nil {
			continue // Skip nil players
		}
		if p.ID == playerID {
			p.ReturnToPlay()
		}
	}
}

func (ls *LineStrategy) SetNewLineup(players []*GamePlayer) {
	ls.Players = players
}

func (ls *LineStrategy) InitializeBoostedStamina(isGoalie bool) {
	staminaBoostFactor := 1.75 // Adjust as needed
	if isGoalie {
		staminaBoostFactor = 75
	}
	ls.TotalStamina = 0
	mode := 0.0
	validPlayerCount := 0

	if isGoalie {
		if len(ls.Players) > 0 && ls.Players[0] != nil {
			ls.CurrentStamina = int(float64(ls.Players[0].CurrentStamina) * staminaBoostFactor)
		} else {
			ls.CurrentStamina = int(100.0 * staminaBoostFactor) // Default goalie stamina
		}
		ls.TotalStamina = ls.CurrentStamina
		return
	}

	for i := range ls.Players {
		if ls.Players[i] == nil {
			continue // Skip nil players
		}
		initialStamina := int(float64(ls.Players[i].CurrentStamina) * staminaBoostFactor)
		mode += float64(initialStamina)
		validPlayerCount++
	}

	// Prevent division by zero if all players are nil
	if validPlayerCount > 0 {
		avg := mode / float64(validPlayerCount)
		ls.CurrentStamina = int(avg)
		ls.TotalStamina = int(avg)
	} else {
		// Fallback if no valid players
		ls.CurrentStamina = int(100.0 * staminaBoostFactor)
		ls.TotalStamina = int(100.0 * staminaBoostFactor)
	}
}

func (ls *LineStrategy) RecoverStaminaOffRink() {
	if ls.CurrentStamina < ls.TotalStamina {
		ls.CurrentStamina += 1
	}
}

func (ls *LineStrategy) DecrementStamina() {
	ls.DecrementStaminaForIntensity(5)
}

// DecrementStaminaForIntensity drains 1 stamina at neutral intensity (<=5)
// and scales up shift drain above 5 (+0.45 per point above 5).
func (ls *LineStrategy) DecrementStaminaForIntensity(intensity uint8) {
	drain := 1.0
	if intensity > 5 {
		drain += float64(intensity-5) * 0.45
	}
	ls.staminaDrainCarry += drain
	whole := int(ls.staminaDrainCarry)
	ls.staminaDrainCarry -= float64(whole)
	if whole > 0 {
		ls.CurrentStamina -= whole
		if ls.CurrentStamina < 0 {
			ls.CurrentStamina = 0
		}
	}
}

func (ls *LineStrategy) HandleTimeOnIce(secondsConsumed int) {
	for _, p := range ls.Players {
		if p == nil {
			continue // Skip nil players (incomplete lineups)
		}
		p.Stats.AddTimeOnIce(secondsConsumed, p.IsOut)
	}
}

func (ls *LineStrategy) EnableStartedGameStat() {
	for _, p := range ls.Players {
		if p == nil {
			continue // Skip nil players (incomplete lineups)
		}
		p.Stats.EnableStartedGame()
	}
}

// GamePlayer -- for
type GamePlayer struct {
	ID uint
	structs.BasePlayer
	CurrentStamina    int
	OneTimerMod       float64
	AgilityMod        float64
	StrengthMod       float64
	LongShotPowerMod  float64
	LongShotAccMod    float64
	CloseShotPowerMod float64
	CloseShotAccMod   float64
	FaceoffMod        float64
	HandlingMod       float64
	PassMod           float64
	StickCheckMod     float64
	BodyCheckMod      float64
	GoalkeepingMod    float64
	GoalieVisionMod   float64
	ShotblockingMod   float64
	IsOut             bool
	FoulOut           bool
	ForcedOut         bool
	SubstituteID      uint
	Stats             PlayerStatsDTO
}

func (g *GamePlayer) CalculateModifiers(isHome bool, hra float64) {
	g.OneTimerMod = calculateAttributeModifier(float64(g.OneTimer), ModifierFactor, isHome, hra)
	g.AgilityMod = calculateAttributeModifier(float64(g.Agility), ModifierFactor, isHome, hra)
	g.StrengthMod = calculateAttributeModifier(float64(g.Strength), ModifierFactor, isHome, hra)
	g.LongShotAccMod = calculateAttributeModifier(float64(g.LongShotAccuracy), ModifierFactor, isHome, hra)
	g.LongShotPowerMod = calculateAttributeModifier(float64(g.LongShotPower), ModifierFactor, isHome, hra)
	g.CloseShotPowerMod = calculateAttributeModifier(float64(g.CloseShotPower), ModifierFactor, isHome, hra)
	g.CloseShotAccMod = calculateAttributeModifier(float64(g.CloseShotAccuracy), ModifierFactor, isHome, hra)
	g.FaceoffMod = calculateAttributeModifier(float64(g.Faceoffs), ModifierFactor, isHome, hra)
	g.HandlingMod = calculateAttributeModifier(float64(g.PuckHandling), ModifierFactor, isHome, hra)
	g.PassMod = calculateAttributeModifier(float64(g.Passing), ModifierFactor, isHome, hra)
	g.StickCheckMod = calculateAttributeModifier(float64(g.StickChecking), ModifierFactor, isHome, hra)
	g.BodyCheckMod = calculateAttributeModifier(float64(g.BodyChecking), ModifierFactor, isHome, hra)
	g.GoalkeepingMod = calculateAttributeModifier(float64(g.Goalkeeping), ModifierFactor, isHome, hra)
	g.GoalieVisionMod = calculateAttributeModifier(float64(g.GoalieVision), ModifierFactor, isHome, hra)
	g.ShotblockingMod = calculateAttributeModifier(float64(g.ShotBlocking), ModifierFactor, isHome, hra)
	g.applyPhysicalSizeModifiers()
}

// applyPhysicalSizeModifiers scales relevant physical/skating modifiers subtly based on
// Height (baseline 73 in / 6'1") and Weight (baseline 200 lbs). Zero values are ignored.
func (g *GamePlayer) applyPhysicalSizeModifiers() {
	if g.Height > 0 {
		hDelta := float64(g.Height) - 73.0
		if hDelta < -6.0 {
			hDelta = -6.0
		}
		if hDelta > 6.0 {
			hDelta = 6.0
		}
		// Longer reach aids stick checks, shot blocking, and goalie net coverage; shorter frames are slightly more agile.
		g.StickCheckMod *= 1.0 + hDelta*0.0075
		g.ShotblockingMod *= 1.0 + hDelta*0.0075
		g.GoalkeepingMod *= 1.0 + hDelta*0.006
		g.AgilityMod *= 1.0 - hDelta*0.005
	}
	if g.Weight > 0 {
		wDelta := (float64(g.Weight) - 200.0) / 10.0
		if wDelta < -4.0 {
			wDelta = -4.0
		}
		if wDelta > 4.0 {
			wDelta = 4.0
		}
		// Extra mass boosts body checking, strength, and shot power; lighter frames are slightly quicker.
		g.BodyCheckMod *= 1.0 + wDelta*0.01
		g.StrengthMod *= 1.0 + wDelta*0.01
		g.CloseShotPowerMod *= 1.0 + wDelta*0.005
		g.LongShotPowerMod *= 1.0 + wDelta*0.005
		g.AgilityMod *= 1.0 - wDelta*0.0075
	}
}

func (g *GamePlayer) scaleAllModifiers(mult float64) {
	g.OneTimerMod *= mult
	g.AgilityMod *= mult
	g.StrengthMod *= mult
	g.LongShotAccMod *= mult
	g.LongShotPowerMod *= mult
	g.CloseShotPowerMod *= mult
	g.CloseShotAccMod *= mult
	g.FaceoffMod *= mult
	g.HandlingMod *= mult
	g.PassMod *= mult
	g.StickCheckMod *= mult
	g.BodyCheckMod *= mult
	g.GoalkeepingMod *= mult
	g.GoalieVisionMod *= mult
	g.ShotblockingMod *= mult
}

func (g *GamePlayer) GoToPenaltyBox(outOfGame bool) {
	g.IsOut = true
	if outOfGame {
		g.ForcedOut = true
	}
}

func (g *GamePlayer) ReturnToPlay() {
	if !g.ForcedOut {
		g.IsOut = false
	}
}

func (p *GamePlayer) AdjustPlusMinus(isScore bool) {
	p.Stats.AdjustPlusMinus(isScore)
}

func (p *GamePlayer) AddShot(isScore, isEvenStrength, isPowerPlay, isShorthanded, isOvertime bool) {
	p.Stats.AddShot(isScore, isEvenStrength, isPowerPlay, isShorthanded, isOvertime)
}

func (p *GamePlayer) AddGoal(isEvenStrength, isPowerPlay, isShorthanded, isOvertime bool) {
	p.Stats.AddGoal(isEvenStrength, isPowerPlay, isShorthanded, isOvertime)
}

func (p *GamePlayer) AddGoalAgainst() {
	p.Stats.AddGoalAgainst()
}

func (p *GamePlayer) AddAssist(isEvenStrength, isPowerPlay, isShorthanded bool) {
	p.Stats.AddAssist(isEvenStrength, isPowerPlay, isShorthanded)
}

func (p *GamePlayer) AddTimeOnIce(seconds int, isPenalty bool) {
	p.Stats.AddTimeOnIce(seconds, isPenalty)
}

func (p *GamePlayer) AddPenaltyTime(seconds int) {
	p.Stats.AddPenaltyTime(seconds)
}

func (p *GamePlayer) AddShotAgainst(isScore bool) {
	p.Stats.AddShotAgainst(isScore)
}

func (p *GamePlayer) AddShotBlocked() {
	p.Stats.AddShotBlocked()
}

func (p *GamePlayer) AddDefensiveHit(isBodyCheck bool) {
	p.Stats.AddDefensiveHit(isBodyCheck)
}

func (p *GamePlayer) AddFaceoff(isWin bool) {
	p.Stats.AddFaceoff(isWin)
}

func (p *GamePlayer) AddShutout() {
	p.Stats.AddShutout()
}

func (p *GamePlayer) AddGoalieStat(scoreType int, isOvertimeLoss bool) {
	p.Stats.AddGoalieStat(scoreType, isOvertimeLoss)
}

func (p *GamePlayer) RecordInjury(injuryID, injuryType, duration uint8) {
	p.IsInjured = true
	p.Stats.RecordInjury(injuryID, injuryType, duration)
}

// Util Structs
// PlayerWeight -- For event checks
type PlayerWeight struct {
	PlayerID uint
	Weight   float64
}

type Penalty struct {
	PenaltyID               uint
	PenaltyName             string
	PenaltyType             uint // 0 == Can occur anywhere, 1 == Defending Zones, 2== Goal Defending Zones
	Severity                string
	Weight                  float64
	IsFight                 bool
	AggressionReq           uint8
	DisciplineReq           uint8
	Context                 string
	PenalizedPlayerID       uint
	PenalizedPlayerPosition string
}

func (p *Penalty) ApplyPlayerInfo(id uint, position string) {
	p.PenalizedPlayerID = id
	p.PenalizedPlayerPosition = position
}

// Line Management Functions and Structs
type RemovalQueue struct {
	PlayerID       uint
	Player         *GamePlayer
	SubstitutionID uint
	LineType       uint
	Idx            uint
}

func filterOutPlayerFromLineup(players []*GamePlayer, playerID uint, lineType uint) ([]*GamePlayer, RemovalQueue) {
	filtered := []*GamePlayer{}
	queue := RemovalQueue{}

	for _, p := range players {
		if p.ID == playerID {
			queue = RemovalQueue{
				PlayerID:       p.ID,
				Player:         p,
				SubstitutionID: p.SubstituteID,
				LineType:       lineType,
			}
			continue
		}
		filtered = append(filtered, p)
	}

	return filtered, queue
}

func GetPlayerFromLine(playerID uint, players []*GamePlayer) RemovalQueue {
	for _, p := range players {
		if p.ID == playerID {
			return RemovalQueue{
				PlayerID:       p.ID,
				Player:         p,
				SubstitutionID: p.SubstituteID,
			}
		}
	}
	return RemovalQueue{}
}

func popPlayerFromBench(bench []*GamePlayer, replacePos string) (*GamePlayer, []*GamePlayer) {
	// Need to change this algorithm so that it doesn't place a backup goalie in replacement for a forward, center, or defender.
	popAt := func(i int) (*GamePlayer, []*GamePlayer) {
		p := bench[i]
		newBench := append(bench[:i], bench[i+1:]...)
		return p, newBench
	}

	for i, p := range bench {
		if p.IsInjured || p.IsOut {
			continue
		}
		if p.Position == replacePos {
			return popAt(i)
		}
	}

	if replacePos != "G" {
		for i, p := range bench {
			if p.IsInjured || p.IsOut {
				continue
			}

			if p.Position != "G" {
				return popAt(i)
			}
		}
	}

	if len(bench) > 0 {
		return popAt(0)
	}

	return &GamePlayer{}, bench
}

func playerIDInLineup(playerID uint, players []*GamePlayer) bool {
	for _, p := range players {
		if p.ID == playerID {
			return true
		}
	}
	return false
}

type TeamStatDTO struct {
	GameDay              string
	TeamID               uint
	Team                 string
	GoalsFor             uint16
	GoalsAgainst         uint16
	Assists              uint16
	Points               uint16
	Period1Score         uint8
	Period2Score         uint8
	Period3Score         uint8
	OTScore              uint8
	PlusMinus            int8
	PenaltyMinutes       uint16
	EvenStrengthGoals    uint8
	EvenStrengthPoints   uint8
	PowerPlayGoals       uint8
	PowerPlayPoints      uint8
	ShorthandedGoals     uint8
	ShorthandedPoints    uint8
	OvertimeGoals        uint8
	Shots                uint16
	ShootingPercentage   float32
	FaceOffWinPercentage float32
	FaceOffsWon          uint
	FaceOffs             uint
	ShotsAgainst         uint16
	Saves                uint16
	SavePercentage       float32
	Shutouts             uint16
}

func (t *TeamStatDTO) AddGoal(isEvenStrength, isPowerPlay, isShorthanded, isOvertime bool) {
	t.GoalsFor++
	t.Points++
	t.PlusMinus++
	if isEvenStrength {
		t.EvenStrengthGoals++
		t.EvenStrengthPoints++
	}
	if isPowerPlay {
		t.PowerPlayGoals++
		t.PowerPlayPoints++
	}
	if isShorthanded {
		t.ShorthandedGoals++
		t.ShorthandedPoints++
	}
	if isOvertime {
		t.OvertimeGoals++
	}
}

func (t *TeamStatDTO) AddGoalAgainst() {
	t.GoalsAgainst++
	t.PlusMinus--
}

func (t *TeamStatDTO) AddAssist(isEvenStrength, isPowerPlay, isShorthanded bool) {
	t.Assists++
	t.Points++
	if isEvenStrength {
		t.EvenStrengthPoints++
	}
	if isPowerPlay {
		t.PowerPlayPoints++
	}
	if isShorthanded {
		t.ShorthandedPoints++
	}
}

func (t *TeamStatDTO) AddPenaltyTime(seconds int) {
	t.PenaltyMinutes += uint16(seconds)
}

func (t *TeamStatDTO) AddShot(isScore, isEvenStrength, isPowerPlay, isShorthanded, isOvertime bool, period uint8) {
	t.Shots++
	if isScore {
		t.AddGoal(isEvenStrength, isPowerPlay, isShorthanded, isOvertime)
		if period == 1 {
			t.Period1Score += 1
		} else if period == 2 {
			t.Period2Score += 1
		} else if period == 3 {
			t.Period3Score += 1
		} else if period > 3 {
			t.OTScore += 1
		}
	}

	t.ShootingPercentage = float32(t.GoalsFor) / float32(t.Shots)
}

func (t *TeamStatDTO) AddShotAgainst(isScore bool) {
	t.ShotsAgainst++
	if isScore {
		t.AddGoalAgainst()
	} else {
		t.Saves++
	}

	t.SavePercentage = float32(t.Saves) / float32(t.ShotsAgainst)
}

func (t *TeamStatDTO) AddFaceoff(isWin bool) {
	t.FaceOffs++
	if isWin {
		t.FaceOffsWon++
	}
	t.FaceOffWinPercentage = float32(t.FaceOffsWon) / float32(t.FaceOffs)
}

func (t *TeamStatDTO) AddShutout() {
	t.Shutouts++
}

type PlayerStatsDTO struct {
	StartedGame          bool
	GameDay              string
	TeamID               uint
	SeasonID             uint
	PlayerID             uint
	Goals                uint16
	Assists              uint16
	Points               uint16
	PlusMinus            int8
	PenaltyMinutes       uint16
	EvenStrengthGoals    uint8
	EvenStrengthPoints   uint8
	PowerPlayGoals       uint8
	PowerPlayPoints      uint8
	ShorthandedGoals     uint8
	ShorthandedPoints    uint8
	OvertimeGoals        uint8
	GameWinningGoals     uint8
	Shots                uint16
	ShootingPercentage   float32
	TimeOnIce            uint
	FaceOffWinPercentage float32
	FaceOffsWon          uint
	FaceOffs             uint
	GoalieWins           uint8
	GoalieLosses         uint8
	GoalieTies           uint8
	OvertimeLosses       uint8
	ShotsAgainst         uint16
	Saves                uint16
	GoalsAgainst         uint16
	SavePercentage       float32
	Shutouts             uint16
	ShotsBlocked         uint16
	BodyChecks           uint16
	StickChecks          uint16
	IsInjured            bool
	DaysOfRecovery       uint8
	InjuryName           uint8
	InjuryType           uint8
}

func (p *PlayerStatsDTO) EnableStartedGame() {
	p.StartedGame = true
}

func (p *PlayerStatsDTO) AdjustPlusMinus(isScore bool) {
	if isScore {
		p.PlusMinus++
	} else {
		p.PlusMinus--
	}
}

func (p *PlayerStatsDTO) AddShot(isScore, isEvenStrength, isPowerPlay, isShorthanded, isOvertime bool) {
	p.Shots++
	if isScore {
		p.AddGoal(isEvenStrength, isPowerPlay, isShorthanded, isOvertime)
	}
	p.ShootingPercentage = float32(p.Goals) / float32(p.Shots)
}

func (p *PlayerStatsDTO) AddGoal(isEvenStrength, isPowerPlay, isShorthanded, isOvertime bool) {
	p.Goals++
	p.Points++
	p.PlusMinus++
	if isEvenStrength {
		p.EvenStrengthGoals++
		p.EvenStrengthPoints++
	}
	if isPowerPlay {
		p.PowerPlayGoals++
		p.PowerPlayPoints++
	}
	if isShorthanded {
		p.ShorthandedGoals++
		p.ShorthandedPoints++
	}
	if isOvertime {
		p.OvertimeGoals++
	}
}

func (p *PlayerStatsDTO) AddGameResult(wonGame bool) {
	if wonGame {
		p.GoalieWins++
	} else {
		p.GoalieLosses++
	}
}

func (p *PlayerStatsDTO) AddGoalAgainst() {
	p.GoalsAgainst++
	p.PlusMinus--
}

func (p *PlayerStatsDTO) AddAssist(isEvenStrength, isPowerPlay, isShorthanded bool) {
	p.Assists++
	p.Points++
	if isEvenStrength {
		p.EvenStrengthPoints++
	}
	if isPowerPlay {
		p.PowerPlayPoints++
	}
	if isShorthanded {
		p.ShorthandedPoints++
	}
}

func (p *PlayerStatsDTO) AddTimeOnIce(seconds int, isPenalty bool) {
	if !isPenalty {
		p.TimeOnIce += uint(seconds)
	}
}

func (p *PlayerStatsDTO) AddPenaltyTime(seconds int) {
	p.PenaltyMinutes += uint16(seconds)
}

func (p *PlayerStatsDTO) AddShotAgainst(isScore bool) {
	p.ShotsAgainst++
	if isScore {
		p.AddGoalAgainst()
	} else {
		p.Saves++
	}

	p.SavePercentage = float32(p.Saves) / float32(p.ShotsAgainst)
}

func (p *PlayerStatsDTO) AddShotBlocked() {
	p.ShotsBlocked += 1
}

func (p *PlayerStatsDTO) AddDefensiveHit(isBodyCheck bool) {
	if isBodyCheck {
		p.BodyChecks += 1
	} else {
		p.StickChecks += 1
	}
}

func (p *PlayerStatsDTO) AddFaceoff(isWin bool) {
	p.FaceOffs++
	if isWin {
		p.FaceOffsWon++
	}
	p.FaceOffWinPercentage = float32(p.FaceOffsWon) / float32(p.FaceOffs)
}

func (p *PlayerStatsDTO) AddShutout() {
	p.Shutouts++
}

func (p *PlayerStatsDTO) AddGoalieStat(scoreType int, isOvertimeLoss bool) {
	if scoreType == 1 {
		p.GoalieWins++
	}
	if scoreType == 2 {
		p.GoalieLosses++
		if isOvertimeLoss {
			p.OvertimeLosses++
		}
	}
	if scoreType == 3 {
		p.GoalieTies++
	}
}

func (p *PlayerStatsDTO) RecordInjury(injuryID, injuryType, duration uint8) {
	p.InjuryName = injuryID
	p.InjuryType = injuryType
	p.DaysOfRecovery = duration
	p.IsInjured = true
}
