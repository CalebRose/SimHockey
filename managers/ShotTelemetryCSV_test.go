package managers

import (
	"encoding/csv"
	"os"
	"path/filepath"
	"testing"

	"github.com/CalebRose/SimHockey/engine"
)

func TestWriteShotTelemetryCSVFile(t *testing.T) {
	game := engine.GameState{
		ShotTelemetry: &engine.ShotTelemetryCollector{Shots: []engine.ShotTelemetry{
			{GameID: 42, ShotNumber: 1, PlayNumber: 5, Period: 2, TimeOnClock: 300,
				Zone: engine.AwayGoal, IsCollegeGame: true, TeamID: 1, ShooterID: 11,
				GoalieID: 21, AssistingPlayerID: 12, IsCloseShot: true, Momentum: -0.4,
				ConsecutivePasses: 6, EffectivePasses: 4, OneTimerMod: 0.6,
				ShotQualityChecked: true, ShotBonus: 0.12, Outcome: "goal",
				ZeroPassStreakBefore: 4, ZeroPassStreakAfter: 5},
			{GameID: 42, ShotNumber: 2, ShooterID: 11, Outcome: "blocked",
				CounterAttackChecked: true, CounterAttackChance: 27.5, CounterAttack: true, CounterAttackNextZone: engine.NeutralZone},
			{GameID: 42, ShotNumber: 3, ShooterID: 11, Outcome: "blocked",
				CounterAttackChecked: true, CounterAttackChance: 20},
			{GameID: 42, ShotNumber: 4, ShooterID: 11, IsShootout: true, Outcome: "missed"},
			{GameID: 42, ShotNumber: 5, ShooterID: 11, Outcome: "goal", ShotQualityChecked: true},
			{GameID: 42, ShotNumber: 6, ShooterID: 11, Outcome: "saved",
				GoalieDecision: "counter", GoalieCounterChecked: true, GoalieCounterChance: 24.5,
				GoalieCounter: true, GoalieCounterNextZone: engine.HomeZone},
		}},
	}
	path := filepath.Join(t.TempDir(), "shots.csv")
	if err := WriteShotTelemetryCSVFile(game, path); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	rows, err := csv.NewReader(file).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 7 {
		t.Fatalf("got %d rows, want header and six shots", len(rows))
	}
	for i, want := range []map[string]string{
		{"game_id": "42", "shot_number": "1", "play_number": "5", "shooter_id": "11",
			"credited_assister_id": "12", "momentum": "-0.4", "consecutive_passes": "6",
			"effective_passes": "4", "team_name": "", "shot_quality_checked": "true", "shot_bonus": "0.12", "outcome": "goal",
			"zero_pass_streak_before": "4", "zero_pass_streak_after": "5"},
		{"shot_number": "2", "play_number": "", "credited_assister_id": "", "shot_quality_checked": "false",
			"shot_bonus": "", "outcome": "blocked", "zero_pass_streak_before": "0", "zero_pass_streak_after": "0",
			"counter_attack_checked": "true", "counter_attack_chance": "27.5", "counter_attack": "true", "counter_attack_next_zone": "Neutral Zone"},
		{"shot_number": "3", "credited_assister_id": "", "shot_quality_checked": "false",
			"shot_bonus": "", "outcome": "blocked", "counter_attack_checked": "true",
			"counter_attack_chance": "20", "counter_attack": "false", "counter_attack_next_zone": ""},
		{"shot_number": "4", "is_shootout": "true", "zero_pass_streak_before": "", "zero_pass_streak_after": "",
			"counter_attack_checked": "false", "counter_attack_chance": "", "counter_attack": "", "counter_attack_next_zone": ""},
		{"shot_number": "5", "credited_assister_id": "", "shot_quality_checked": "true", "shot_bonus": "0", "outcome": "goal"},
		{"shot_number": "6", "outcome": "saved", "goalie_decision": "counter",
			"goalie_counter_checked": "true", "goalie_counter_chance": "24.5",
			"goalie_counter": "true", "goalie_counter_next_zone": "Home Zone"},
	} {
		got := make(map[string]string)
		for j, key := range rows[0] {
			got[key] = rows[i+1][j]
		}
		for key, value := range want {
			if got[key] != value {
				t.Errorf("row %d: %s = %q, want %q", i+1, key, got[key], value)
			}
		}
	}
	if err := WriteShotTelemetryCSVFile(engine.GameState{}, path); err == nil {
		t.Error("expected an error when telemetry is disabled")
	}
}
