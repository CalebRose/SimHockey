package engine

// ShotTelemetry records the state at the start of an attempt and its eventual outcome.
type ShotTelemetry struct {
	GameID                uint
	ShotNumber            int
	Period                uint8
	TimeOnClock           uint16
	Zone                  string
	IsCollegeGame         bool
	IsShootout            bool
	TeamID                uint
	TeamName              string
	ShooterID             uint
	GoalieID              uint
	AssistingPlayerID     uint
	IsCloseShot           bool
	Momentum              float64
	ConsecutivePasses     uint8
	EffectivePasses       uint8
	ZeroPassStreakBefore  uint
	ZeroPassStreakAfter   uint
	CounterAttackChecked  bool
	CounterAttackChance   float64
	CounterAttack         bool
	CounterAttackNextZone string
	GoalieDecision        string
	GoalieCounterChecked  bool
	GoalieCounterChance   float64
	GoalieCounter         bool
	GoalieCounterNextZone string
	OneTimerMod           float64
	ShotBonus             float64
	ShotQualityChecked    bool
	Outcome               string
	PlayNumber            int
}

type ShotTelemetryCollector struct {
	Shots []ShotTelemetry
}

func (gs *GameState) startShotTelemetry(shooter, goalie *GamePlayer, isCloseShot, isShootout bool) ShotTelemetry {
	return ShotTelemetry{
		GameID:            gs.GameID,
		Period:            gs.Period,
		TimeOnClock:       gs.TimeOnClock,
		Zone:              gs.PuckLocation,
		IsCollegeGame:     gs.IsCollegeGame,
		IsShootout:        isShootout,
		TeamID:            uint(shooter.TeamID),
		TeamName:          shooter.Team,
		ShooterID:         shooter.ID,
		GoalieID:          goalie.ID,
		IsCloseShot:       isCloseShot,
		Momentum:          gs.Momentum,
		ConsecutivePasses: gs.ConsecutivePasses,
		EffectivePasses:   gs.GetConsecutivePassingBonus(),
		OneTimerMod:       shooter.OneTimerMod,
		Outcome:           "unresolved",
	}
}

func (gs *GameState) recordShotTelemetry(shot *ShotTelemetry) {
	shot.ShotNumber = len(gs.ShotTelemetry.Shots) + 1
	gs.ShotTelemetry.Shots = append(gs.ShotTelemetry.Shots, *shot)
}
