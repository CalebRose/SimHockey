package engine

const (
	HomeGoal                    string  = "Home Goal"
	HomeZone                    string  = "Home Zone"
	NeutralZone                 string  = "Neutral Zone"
	AwayZone                    string  = "Away Zone"
	AwayGoal                    string  = "Away Goal"
	Defender                    string  = "D"
	Forward                     string  = "F"
	Center                      string  = "C"
	Goalie                      string  = "G"
	Rebound                     string  = "Rebound"
	Defense                     string  = "Defense"
	ShotBlock                   string  = "ShotBlock"
	Faceoff                     string  = "Faceoff"
	Pass                        string  = "Pass"
	ExtremelyEasyReq            float64 = 4
	VeryEasyReq                 float64 = 6
	EasyReq                     float64 = 8
	BaseReq                     float64 = 10
	SlightlyDiffReq             float64 = 12
	DiffReq                     float64 = 14
	ToughReq                    float64 = 17
	CritSuccess                 int     = 20
	CritFail                    int     = 1
	Heads                       int     = 1
	Tails                       int     = 1
	ModifierFactor              float64 = 1.3 // Adjust as needed for your testing
	ScaleFactor                 float64 = 1.7 // Adjust as needed for your testing
	MinorPenalty                string  = "Minor Penalty"
	MajorPenalty                string  = "Major Penalty"
	Misconduct                  string  = "Misconduct"
	GameMisconduct              string  = "Game Misconduct"
	MatchPenalty                string  = "Match Penalty"
	BodyCheck                   string  = "BodyCheck"
	StickCheck                  string  = "StickCheck"
	General                     string  = "General"
	Fight                       string  = "Fight"
	ShootoutMomenumModifier     float64 = 0.375
	initialMomentum             float64 = -1.5
	RegularPeriodTime           uint16  = 1200
	OvertimePeriodTime          uint16  = 300
	MaxTimeOnClock              uint16  = 65000
	GoalieStaminaThreshold      uint8   = 30
	ForwardShiftLimit           int     = 40
	DefenderShiftLimit          int     = 25
	MinForwardStaminaThreshold  int     = 0
	MinDefenderStaminaThreshold int     = 0

	// Puck State Constants
	PuckStateClear     = "Clear"     // Normal possession
	PuckStateContested = "Contested" // Multiple players battling
	PuckStateLoose     = "Loose"     // No clear possession
	PuckStateCovered   = "Covered"   // Goalie has covered the puck
)

// Event Constants
const (
	// Event IDs
	FaceoffID          uint8 = 1
	PhysDefenseCheckID uint8 = 2
	DexDefenseCheckID  uint8 = 3
	PassCheckID        uint8 = 4
	LongPassCheckID    uint8 = 42
	PassBackCheckID    uint8 = 43
	AgilityCheckID     uint8 = 5
	WristshotCheckID   uint8 = 6
	SlapshotCheckID    uint8 = 7
	// Event Type IDs
	SlapShotID       uint8 = 1
	PuckBattleID     uint8 = 37 // New: Puck battle events
	PuckBattleWinID  uint8 = 38 // Outcome: Win puck battle
	PuckBattleLoseID uint8 = 39 // Outcome: Lose puck battle
	PuckScrambleID   uint8 = 40 // Multiple player scramble
	PuckCoveredID    uint8 = 41
	PenaltyCheckID   uint8 = 8
	InjuryCheckID    uint8 = 44

	// Zone IDs
	HomeGoalZoneID uint8 = 9
	HomeZoneID     uint8 = 10
	NeutralZoneID  uint8 = 11
	AwayZoneID     uint8 = 12
	AwayGoalZoneID uint8 = 13

	// Outcome IDs
	DefenseTakesPuckID   uint8 = 14
	CarrierKeepsPuckID   uint8 = 15
	DefenseStopAgilityID uint8 = 16
	OffenseMovesUpID     uint8 = 17
	GeneralPenaltyID     uint8 = 18
	FightPenaltyID       uint8 = 20
	InterceptedPassID    uint8 = 21
	ReceivedPassID       uint8 = 22
	HomeFaceoffWinID     uint8 = 23
	AwayFaceoffWinID     uint8 = 24
	InAccurateShotID     uint8 = 25
	ShotBlockedID        uint8 = 26
	GoalieSaveID         uint8 = 27
	GoalieReboundID      uint8 = 28
	ShotOnGoalID         uint8 = 29
	GoalieHoldID         uint8 = 30
	NoOneOpenID          uint8 = 31
	ReceivedLongPassID   uint8 = 32
	ReceivedBackPassID   uint8 = 33
	EnteringShootout     uint8 = 34
	WSShootoutID         uint8 = 35
	CSShootoutID         uint8 = 36

	// Injury Outcome IDs
	MinorInjuryID    uint8 = 45
	ModerateInjuryID uint8 = 46
	SevereInjuryID   uint8 = 47
	CriticalInjuryID uint8 = 48
)

// Magic Numbers
//
//	CollegeBaseShot float64 = 15.6 // Original == 15.325 // 15.45 // 15.6 // 17.15
//	ProBaseShot     float64 = 16   // Original == 15.75 // 15.9 // 16 // 17.55
const (
	ShotAccuracyReq       float64 = 8
	CollegeBaseShot       float64 = 16.5
	ProBaseShot           float64 = 16.95
	BasePassBonusModifier int     = 10
)

// PenaltyIDs
