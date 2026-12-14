package engine

import (
	"fmt"
	"sort"

	util "github.com/CalebRose/SimHockey/_util"
	"github.com/CalebRose/SimHockey/structs"
)

func LoadAllLineStrategies(pb structs.PlayBookDTO, gameRoster []*GamePlayer) ([]LineStrategy, []LineStrategy, []LineStrategy, []uint) {
	rosterMap := getGameRosterMap(gameRoster)

	pbfl := pb.Forwards
	pbdl := pb.Defenders
	pbgl := pb.Goalies
	forwardLines, fIDs := LoadLineStrategies(pbfl, rosterMap)
	defenderLines, dIDs := LoadLineStrategies(pbdl, rosterMap)
	goalieLines, gIDs := LoadLineStrategies(pbgl, rosterMap)
	activeIDs := []uint{}
	activeIDs = append(activeIDs, fIDs...)
	activeIDs = append(activeIDs, dIDs...)
	activeIDs = append(activeIDs, gIDs...)

	return forwardLines, defenderLines, goalieLines, activeIDs
}

func LoadLineStrategies(lines []structs.BaseLineup, rosterMap map[uint]*GamePlayer) ([]LineStrategy, []uint) {
	lineStrategies := []LineStrategy{}
	activeIDs := []uint{}
	triggerGoalieReSort := false
	goalieLines := []LineStrategy{}

	for _, l := range lines {
		players := []*GamePlayer{}
		switch l.LineType {
		case 1:
			// Forward line - check for nil players before adding
			center := rosterMap[l.CenterID]
			forward1 := rosterMap[l.Forward1ID]
			forward2 := rosterMap[l.Forward2ID]

			if center != nil {
				players = append(players, center)
				activeIDs = append(activeIDs, l.CenterID)
			}
			if forward1 != nil {
				players = append(players, forward1)
				activeIDs = append(activeIDs, l.Forward1ID)
			}
			if forward2 != nil {
				players = append(players, forward2)
				activeIDs = append(activeIDs, l.Forward2ID)
			}
			team := ""
			if center != nil {
				team = center.Team
			} else if forward1 != nil {
				team = forward1.Team
			} else if forward2 != nil {
				team = forward2.Team
			}
			// Log warning if lineup is incomplete
			if len(players) < 3 {
				fmt.Printf("WARNING: %s Forward line incomplete - only %d/3 players available (C:%t F1:%t F2:%t)\n",
					team, len(players), center != nil, forward1 != nil, forward2 != nil)
			}
		case 2:
			// Defender line - check for nil players before adding
			defender1 := rosterMap[l.Defender1ID]
			defender2 := rosterMap[l.Defender2ID]

			if defender1 != nil {
				players = append(players, defender1)
				activeIDs = append(activeIDs, l.Defender1ID)
			}
			if defender2 != nil {
				players = append(players, defender2)
				activeIDs = append(activeIDs, l.Defender2ID)
			}
			team := ""
			if defender1 != nil {
				team = defender1.Team
			} else if defender2 != nil {
				team = defender2.Team
			}
			// Log warning if lineup is incomplete
			if len(players) < 2 {
				fmt.Printf("WARNING: %s Defender line incomplete - only %d/2 players available (D1:%t D2:%t)\n",
					team, len(players), defender1 != nil, defender2 != nil)
			}
		default:
			// Goalie line
			goalie := rosterMap[l.GoalieID]
			if goalie != nil {
				if goalie.GoalieStamina < GoalieStaminaThreshold {
					triggerGoalieReSort = true
				}
				players = append(players, goalie)
				activeIDs = append(activeIDs, l.GoalieID)
			} else {
				fmt.Printf("WARNING: Goalie position empty - no goalie available for lineup\n")
			}
		}

		ls := LineStrategy{
			Players:                 players,
			Allocations:             l.Allocations,
			GoalieCounterPreference: l.GoalieCounterPreference,
			CenterID:                l.CenterID,
			Forward1ID:              l.Forward1ID,
			Forward2ID:              l.Forward2ID,
			Defender1ID:             l.Defender1ID,
			Defender2ID:             l.Defender2ID,
		}
		if l.LineType == 3 && triggerGoalieReSort {
			goalieLines = append(goalieLines, ls)
		} else {
			lineStrategies = append(lineStrategies, ls)
		}
	}

	// Trigger if the first goalie line is below the threshold
	if triggerGoalieReSort {
		// Only two goalie lines, so really just swap the two
		sort.Slice(goalieLines, func(i, j int) bool {
			iPlayer := goalieLines[i].Players[0]
			jPlayer := goalieLines[j].Players[0]
			return iPlayer.GoalieStamina > jPlayer.GoalieStamina
		})

		lineStrategies = append(lineStrategies, goalieLines...)
	}

	return lineStrategies, activeIDs
}

func LoadGameRoster(isCollegeGame bool, collegePlayers []structs.CollegePlayer, professionalPlayers []structs.ProfessionalPlayer, seasonID uint, gameDay string, isHome bool, hra float64) []*GamePlayer {
	if isCollegeGame {
		return LoadCollegeRoster(collegePlayers, seasonID, gameDay, isHome, hra)
	}
	return LoadProfessionalRoster(professionalPlayers, seasonID, gameDay, isHome, hra)
}

func LoadCollegeRoster(roster []structs.CollegePlayer, seasonID uint, gameDay string, isHome bool, hra float64) []*GamePlayer {
	players := []*GamePlayer{}
	for _, p := range roster {
		gp := LoadCollegePlayer(p, seasonID, gameDay, isHome, hra)
		players = append(players, &gp)
	}
	return players
}

func LoadCollegePlayer(p structs.CollegePlayer, seasonID uint, gameDay string, isHome bool, hra float64) GamePlayer {
	stamina := int(p.Stamina)
	if p.Position == Goalie && p.GoalieStamina > 0 {
		stamina = int(p.GoalieStamina)
	}
	gamePlayer := GamePlayer{
		ID:             p.ID,
		BasePlayer:     p.BasePlayer,
		CurrentStamina: stamina,
		Stats: PlayerStatsDTO{
			PlayerID: p.ID,
			TeamID:   uint(p.TeamID),
			SeasonID: seasonID,
			GameDay:  gameDay,
		},
	}
	gamePlayer.CalculateModifiers(isHome, hra)
	applyMoraleAndCompetitiveness(&gamePlayer)
	applyPerGameDeviations(&gamePlayer)

	return gamePlayer
}

func LoadProfessionalRoster(roster []structs.ProfessionalPlayer, seasonID uint, gameDay string, isHome bool, hra float64) []*GamePlayer {
	players := []*GamePlayer{}
	for _, p := range roster {
		gp := LoadProfessionalPlayer(p, seasonID, gameDay, isHome, hra)
		players = append(players, &gp)
	}
	return players
}

func LoadProfessionalPlayer(p structs.ProfessionalPlayer, seasonID uint, gameDay string, isHome bool, hra float64) GamePlayer {
	stamina := int(p.Stamina)
	if p.Position == Goalie && p.GoalieStamina > 0 {
		stamina = int(p.GoalieStamina)
	}
	gamePlayer := GamePlayer{
		ID:             p.ID,
		BasePlayer:     p.BasePlayer,
		CurrentStamina: stamina,
		Stats: PlayerStatsDTO{
			PlayerID: p.ID,
			TeamID:   uint(p.TeamID),
			SeasonID: seasonID,
			GameDay:  gameDay,
		},
	}
	gamePlayer.CalculateModifiers(isHome, hra)
	applyMoraleAndCompetitiveness(&gamePlayer)
	applyPerGameDeviations(&gamePlayer)

	return gamePlayer
}

func clampRatingUint8(val int) uint8 {
	if val < 1 {
		return 1
	}
	if val > 100 {
		return 100
	}
	return uint8(val)
}

// applyMoraleAndCompetitiveness applies a pre-game modifier scale based on PlayerMorale (1..100)
// and Competitiveness (1..9, 5=Average). Higher Competitiveness also softens low-morale slumps.
func applyMoraleAndCompetitiveness(gp *GamePlayer) {
	if gp.PlayerMorale == 0 && gp.Competitiveness == 0 {
		return
	}
	compDelta := 0.0
	if gp.Competitiveness > 0 {
		compDelta = float64(gp.Competitiveness) - 5.0
		if compDelta < -4.0 {
			compDelta = -4.0
		}
		if compDelta > 4.0 {
			compDelta = 4.0
		}
	}

	moraleMod := 0.0
	if gp.PlayerMorale > 0 {
		morale := float64(gp.PlayerMorale)
		if morale > 100.0 {
			morale = 100.0
		}
		if morale >= 80.0 {
			moraleMod = ((morale - 80.0) / 20.0) * 0.01 // +0% at 80 up to +1% at 100
		} else {
			moraleMod = ((morale - 80.0) / 80.0) * 0.06 // down to -6% near 0
			// Competitive players resist low-morale drop-offs by up to 20%; lazy players suffer up to 20% more.
			moraleMod *= 1.0 - compDelta*0.05
		}
	}

	compMod := compDelta * 0.005 // -2% (Lazy) to +2% (Cutthroat)
	mult := 1.0 + moraleMod + compMod
	if mult < 0.90 {
		mult = 0.90
	}
	if mult > 1.05 {
		mult = 1.05
	}
	if mult != 1.0 {
		gp.scaleAllModifiers(mult)
	}
}

// applyPerGameDeviations fluctuates a player's in-game Discipline, Aggression,
// and InjuryRating once per game within [-deviation, +deviation] (clamped 1..100)
// without mutating persisted player records.
func applyPerGameDeviations(gp *GamePlayer) {
	if gp.DisciplineDeviation > 0 {
		dev := int(gp.DisciplineDeviation)
		gp.Discipline = clampRatingUint8(int(gp.Discipline) + util.GenerateIntFromRange(-dev, dev))
		gp.Aggression = clampRatingUint8(int(gp.Aggression) + util.GenerateIntFromRange(-dev, dev))
	}
	if gp.InjuryDeviation > 0 {
		dev := int(gp.InjuryDeviation)
		gp.InjuryRating = clampRatingUint8(int(gp.InjuryRating) + util.GenerateIntFromRange(-dev, dev))
	}
}

func getGameRosterMap(roster []*GamePlayer) map[uint]*GamePlayer {
	rosterMap := make(map[uint]*GamePlayer)

	for _, p := range roster {
		rosterMap[p.ID] = p
	}

	return rosterMap
}

func LoadBenchPlayers(activeIDs []uint, roster []*GamePlayer) []*GamePlayer {
	benchPlayers := []*GamePlayer{}
	activeIDMap := make(map[uint]bool)

	for _, id := range activeIDs {
		activeIDMap[id] = true
	}

	for _, p := range roster {
		if activeIDMap[p.ID] {
			continue
		}
		benchPlayers = append(benchPlayers, p)
	}
	return benchPlayers
}
