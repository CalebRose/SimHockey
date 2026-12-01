package managers

import (
	"encoding/csv"
	"fmt"
	"os"
	"strconv"

	"github.com/CalebRose/SimHockey/engine"
)

func WriteShotTelemetryCSVFile(game engine.GameState, filename string) error {
	if game.ShotTelemetry == nil {
		return fmt.Errorf("shot telemetry was not enabled for game %d", game.GameID)
	}

	file, err := os.Create(filename)
	if err != nil {
		return fmt.Errorf("create shot telemetry file %s: %w", filename, err)
	}

	rows := [][]string{{
		"game_id", "shot_number", "play_number", "period", "time_on_clock_seconds", "zone",
		"is_college_game", "is_shootout", "team_id", "shooter_id", "goalie_id", "credited_assister_id",
		"shot_type", "team_name", "momentum", "consecutive_passes", "effective_passes", "one_timer_modifier",
		"shot_quality_checked", "shot_bonus", "outcome", "zero_pass_streak_before", "zero_pass_streak_after",
		"counter_attack_checked", "counter_attack_chance", "counter_attack", "counter_attack_next_zone",
		"goalie_decision", "goalie_counter_checked", "goalie_counter_chance", "goalie_counter", "goalie_counter_next_zone",
	}}
	for _, shot := range game.ShotTelemetry.Shots {
		playNumber := ""
		if shot.PlayNumber > 0 {
			playNumber = strconv.Itoa(shot.PlayNumber)
		}
		assisterID := ""
		if shot.AssistingPlayerID > 0 {
			assisterID = strconv.FormatUint(uint64(shot.AssistingPlayerID), 10)
		}
		shotType := "long"
		if shot.IsCloseShot {
			shotType = "close"
		}
		shotBonus := ""
		if shot.ShotQualityChecked {
			shotBonus = strconv.FormatFloat(shot.ShotBonus, 'g', -1, 64)
		}
		streakBefore, streakAfter := "", ""
		if !shot.IsShootout {
			streakBefore = strconv.FormatUint(uint64(shot.ZeroPassStreakBefore), 10)
			streakAfter = strconv.FormatUint(uint64(shot.ZeroPassStreakAfter), 10)
		}
		counterChance, counterAttack := "", ""
		if shot.CounterAttackChecked {
			counterChance = strconv.FormatFloat(shot.CounterAttackChance, 'g', -1, 64)
			counterAttack = strconv.FormatBool(shot.CounterAttack)
		}
		goalieCounterChance, goalieCounter := "", ""
		if shot.GoalieCounterChecked {
			goalieCounterChance = strconv.FormatFloat(shot.GoalieCounterChance, 'g', -1, 64)
			goalieCounter = strconv.FormatBool(shot.GoalieCounter)
		}
		rows = append(rows, []string{
			strconv.FormatUint(uint64(shot.GameID), 10), strconv.Itoa(shot.ShotNumber), playNumber,
			strconv.Itoa(int(shot.Period)), strconv.Itoa(int(shot.TimeOnClock)), shot.Zone,
			strconv.FormatBool(shot.IsCollegeGame), strconv.FormatBool(shot.IsShootout),
			strconv.FormatUint(uint64(shot.TeamID), 10), strconv.FormatUint(uint64(shot.ShooterID), 10),
			strconv.FormatUint(uint64(shot.GoalieID), 10), assisterID, shotType,
			shot.TeamName,
			strconv.FormatFloat(shot.Momentum, 'g', -1, 64), strconv.Itoa(int(shot.ConsecutivePasses)),
			strconv.Itoa(int(shot.EffectivePasses)), strconv.FormatFloat(shot.OneTimerMod, 'g', -1, 64),
			strconv.FormatBool(shot.ShotQualityChecked), shotBonus, shot.Outcome, streakBefore, streakAfter,
			strconv.FormatBool(shot.CounterAttackChecked), counterChance, counterAttack, shot.CounterAttackNextZone,
			shot.GoalieDecision, strconv.FormatBool(shot.GoalieCounterChecked), goalieCounterChance, goalieCounter, shot.GoalieCounterNextZone,
		})
	}

	writer := csv.NewWriter(file)
	writeErr := writer.WriteAll(rows)
	closeErr := file.Close()
	if writeErr != nil {
		return fmt.Errorf("write shot telemetry file %s: %w", filename, writeErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close shot telemetry file %s: %w", filename, closeErr)
	}
	return nil
}
