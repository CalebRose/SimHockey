SimHockey 2027 Engine Works: Shot-Spam Meta Analysis & Zero-DB Local Test Season Plan
Scope: Analysis of SimHockey (feat/2027-engine-work) and compliance review against simsn-interface-v2/AGENTS.MD. No engine or interface code was modified.

1. Executive Summary
The current SimHockey engine rewards high-volume, 0-pass shooting ("playing the odds") over attribute-driven playmaking and shooting skill due to five compounding factors:

Float-to-Int Truncation Bug in [HandleShot](file:///c:/Users/chris/GamesProj/SIMSN/SimHockey/engine/events.go#L961-L977): CloseShotAccMod, CloseShotPowerMod, LongShotAccMod, and LongShotPowerMod (which are attribute / 10 floats in roughly 0.0–2.5) are cast to int(...). Every attribute from 10 to 19 truncates to 1, and 0 to 9 truncates to 0, erasing almost all shooter attribute separation.
Goalie Attribute Scale Mismatch: On long/wrist shots ([events.go#L976](file:///c:/Users/chris/GamesProj/SIMSN/SimHockey/engine/events.go#L976)), goalKeepingMod uses raw float64(goalie.GoalieVision) (~10–25) instead of goalie.GoalieVisionMod (~1.0–2.5), unlike close shots which use goalie.GoalkeepingMod.
Logarithmic Compression vs. Flat d20 Variance: [calculateModifier](file:///c:/Users/chris/GamesProj/SIMSN/SimHockey/engine/util.go#L388-L390) (1.7 * ln(mod + 1)) compresses a 10-vs-20 attribute gap to ~0.69 (~3.45% on a uniform 1..20 roll). Because flat d20 variance dominates, taking more shots beats having better shooters.
Empirical Shot-Spam Baseline: Existing outputs in [comparative_summary_statistics.csv](file:///c:/Users/chris/GamesProj/SIMSN/SimHockey/test_analysis/output/comparative_summary_statistics.csv) show 100.4–108.6 total shots/game (~52/team) at 3.28%–4.73% shooting, while [team_shot_bonus_analysis.csv](file:///c:/Users/chris/GamesProj/SIMSN/SimHockey/test_analysis/output/team_shot_bonus_analysis.csv) shows shot-spamming teams (e.g., BEMI, BSU, Team ID 8) taking 93%–94% of their shots with 0 passes and still converting at 3.8%–5.0%.
Zero Counter-Attack Punishment: Missed shots frequently stay with the offense via [HandleReboundAfterShot](file:///c:/Users/chris/GamesProj/SIMSN/SimHockey/engine/events.go#L907-L949), saved shots often whistle dead via faceOffCheck = 20 in [handleDefensiveGoalZoneEvents](file:///c:/Users/chris/GamesProj/SIMSN/SimHockey/engine/events.go#L167-L191), and ZoneModifiers.TurnoverChance in [HockeySystems.go](file:///c:/Users/chris/GamesProj/SIMSN/SimHockey/structs/HockeySystems.go#L22-L29) is defined and populated on systems but never read in engine/.
2. Mapping Out a Zero-DB-Write Local Test Season
Why Existing Test Runners Are Not Zero-DB-Write
[managers.RunGames()](file:///c:/Users/chris/GamesProj/SIMSN/SimHockey/managers/GameManager.go#L32-L43) routes to [generateAndRunTestGames](file:///c:/Users/chris/GamesProj/SIMSN/SimHockey/managers/GameManager.go#L1798-L1838) when ts.IsTesting == true.
Even in testing mode, [runTestGamesOnly](file:///c:/Users/chris/GamesProj/SIMSN/SimHockey/managers/GameManager.go#L1853-L2013) reads from the database (FindAllCollegeTeams, GetAllCollegePlayers, GetCollegeLineupsMap, PrepareGames) and writes to the database at line 2010 (repository.SaveTimestamp(ts, db)).
Recommended Zero-DB-Write Architecture
The core engine ([engine.RunGamesWithShotTelemetry](file:///c:/Users/chris/GamesProj/SIMSN/SimHockey/engine/basegame.go#L14-L16)) is pure in-memory Go—it accepts []structs.GameDTO and returns []engine.GameState with full play-by-play, box scores, and shot telemetry.

Offline Runner (Zero DB, Zero Firebase):

Create a standalone Go test or local CLI entrypoint (e.g., under engine/ or cmd/local_season/) that never imports dbprovider, repository, or firebase.
Construct []structs.GameDTO from either:
Synthetic Archetype/Meta Teams (best for controlled A/B testing of shot spam vs. passing/skill), or
A one-time read-only JSON snapshot of real CHL/PHL teams/rosters/lineups if real-league distributions are needed offline.
Write outputs using the existing CSV exporters ([WriteBoxScoreFile](file:///c:/Users/chris/GamesProj/SIMSN/SimHockey/managers/CSVManager.go#L449), WritePlayByPlayCSVFile, [WriteShotTelemetryCSVFile](file:///c:/Users/chris/GamesProj/SIMSN/SimHockey/managers/ShotTelemetryCSV.go#L12-L68)) into test_results/test_run_<label>/, then analyze with [analyze_data.py](file:///c:/Users/chris/GamesProj/SIMSN/SimHockey/test_analysis/analyze_data.py) and [multi_folder_analysis.py](file:///c:/Users/chris/GamesProj/SIMSN/SimHockey/test_analysis/multi_folder_analysis.py).
Test Season Matrix (8 Teams, Double Round-Robin = 56 Games per Run, ~3 Runs = 168 Games): Test 4 strategy profiles across Mid (12–14) and Elite (17–19) attribute tiers:

Shot Spam (AGZShot/AZShot maxed, Pass min): High-volume 0-pass shooting (OffensiveCrashNet / Offensive212Forecheck).
Pass-First / One-Timer (AGZPass/AZPass high, Shot moderate): Builds ConsecutivePasses + Momentum for Playmaker → Sniper looks (OffensiveCycleGame / OffensiveUmbrella).
Balanced / Transition (OffensiveQuickTransition + 1-2-2): Mix of Agility zone entries, LongPass, and selective shots.
Counter-Attacking Trap (DefensiveNeutralTrap / DefensiveLeftWingLock): Designed to punish predictable shot-spam entries and turn blocked/missed shots into odd-man rushes.
Target Validation Metrics (via test_analysis):

Shots_Per_Game drops from ~104 combined (~52/team) toward realistic 55–68 combined (~28–34/team).
Elite shooters and playmakers meaningfully outscore low-attribute shot-spammers.
0-pass shot spam has lower Goal_Percentage and higher turnover / goals-against-on-counter rates than 2+ pass possessions.
3. Recommended Engine Fixes
A. Immediate Bugs & Attribute-Loss Fixes
Remove int(...) Truncation in HandleShot ([engine/events.go#L961-L977](file:///c:/Users/chris/GamesProj/SIMSN/SimHockey/engine/events.go#L961-L977)):
Change accuracy and power from int to float64 so CloseShotAccMod, CloseShotPowerMod, LongShotAccMod, and LongShotPowerMod retain full decimal precision.
Fix Goalie Vision Scale Mismatch ([engine/events.go#L976](file:///c:/Users/chris/GamesProj/SIMSN/SimHockey/engine/events.go#L976)):
Change float64(goalie.GoalieVision) to goalie.GoalieVisionMod.
Fix Overtime Flag & Nil Defender Guard in HandleShot ([engine/events.go#L1044](file:///c:/Users/chris/GamesProj/SIMSN/SimHockey/engine/events.go#L1044), [#L1076](file:///c:/Users/chris/GamesProj/SIMSN/SimHockey/engine/events.go#L1076), [#L1083](file:///c:/Users/chris/GamesProj/SIMSN/SimHockey/engine/events.go#L1083)):
Pass gs.Period > 3 to pb.AddShot(...) on missed/saved shots (currently hardcoded false), and guard defender != nil (and check goalie.IsInjured instead of defender.IsInjured in the save branch).
B. Making Outcomes Attribute-Driven (Cracking the Shot-Spam Odds)
Widen Attribute Separation vs. RNG Variance ([engine/util.go#L11-L37](file:///c:/Users/chris/GamesProj/SIMSN/SimHockey/engine/util.go#L11-L37), [#L388-L390](file:///c:/Users/chris/GamesProj/SIMSN/SimHockey/engine/util.go#L388-L390)):
calculateModifier (1.7 * ln(mod + 1)) flattens high-end attributes against a uniform 1..20 roll. Increasing ScaleFactor (or using a steeper/linear delta between shooter and goalie modifiers, paired with a tighter central distribution such as 2d10 instead of 1d20) makes CloseShotPower, LongShotPower, CloseShotAccuracy, LongShotAccuracy, Goalkeeping, and GoalieVision decisive rather than noise.
Penalize 0-Pass / Unprepared Shots & Reward Setup ([engine/events.go#L1048-L1063](file:///c:/Users/chris/GamesProj/SIMSN/SimHockey/engine/events.go#L1048-L1063), [engine/systemutils.go#L206-L209](file:///c:/Users/chris/GamesProj/SIMSN/SimHockey/engine/systemutils.go#L206-L209)):
Currently ConsecutivePasses == 0 gives shotBonus = 0 with no penalty. Adding a base check penalty (e.g., +1.5 to +2.5 on baseCheck when ConsecutivePasses == 0, especially on AwayZone/HomeZone long shots) forces teams to use Pass / Agility to create high-danger looks.
Tighten guardOffensiveShotPassWeights (e.g., cap ShotWeight <= 2 * PassWeight instead of 4 * PassWeight, or scale ShotWeight down when ConsecutivePasses == 0).
Weight PuckHandling / shooting attributes into shot accuracy and block avoidance so low-skill players cannot brute-force goals by maxing AGZShot/AZShot sliders.
C. Over-Shooting Punishment & Counter-Attacks
Track Shot-Spam / Unassisted Shot Pressure in GameState:
Add a per-possession (or rolling) counter such as UnassistedShotStreak / PossessionShotsWithoutPass in [GameState](file:///c:/Users/chris/GamesProj/SIMSN/SimHockey/engine/gamestructs.go). Each consecutive 0-pass shot increases defensive StickCheckWeight / ShotblockingMod as defenders anticipate the forced shot.
Turn Blocked & Low-Quality Missed Shots into Transition Counter-Attacks:
In [HandleShot](file:///c:/Users/chris/GamesProj/SIMSN/SimHockey/engine/events.go#L1002-L1028), when a shot is blocked (ShotBlockedID)—especially a 0-pass or long-range shot—instead of leaving the defender stationary in HomeGoal/HomeZone, give a transition chance (scaled by defender AgilityMod/PassMod and offensive ZoneModifiers.TurnoverChance) to:
Advance the puck one zone immediately (HomeGoal → HomeZone or HomeZone → NeutralZone), and/or
Grant the counter-attacking team a Momentum boost (e.g., +0.75 to +1.25 above initialMomentum, or TriggerBreakaway() on a high roll) representing an odd-man rush against pinched attackers.
Reduce Dead-Puck Whistles on Saves & Wire Up TurnoverChance:
In [handleDefensiveGoalZoneEvents](file:///c:/Users/chris/GamesProj/SIMSN/SimHockey/engine/events.go#L167-L191), faceOffCheck = 20 freezes play too often after routine perimeter saves. Lowering faceOffCheck (or scaling it inversely on ConsecutivePasses == 0 / long-shot saves) lets the goalie outlet (DGZPass/DGZLongPass) to start a breakout.
Wire [ZoneModifiers.TurnoverChance](file:///c:/Users/chris/GamesProj/SIMSN/SimHockey/structs/HockeySystems.go#L28) into [ApplySystemModifiersToEventWeights](file:///c:/Users/chris/GamesProj/SIMSN/SimHockey/engine/systemutils.go#L79-L119) and counter-attack checks so aggressive shot-heavy systems (OffensiveCrashNet, Offensive212Forecheck) pay their intended transition cost.
4. Interface (AGENTS.MD) Compliance Notes
Per [simsn-interface-v2/AGENTS.MD](file:///c:/Users/chris/GamesProj/SIMSN/simsn-interface-v2/AGENTS.MD):

Keep all test-season and engine-tuning runners strictly backend-only; never expose admin or test-season actions in the UI bundle.
If any new gameplan sliders, system fields, or play-by-play counter-attack event IDs are later surfaced in the UI, schema changes must be additive and backward-compatible, with TypeScript types, src/services, SimHockeyContext.tsx, and src/_design components updated together and verified via npm run type-check, npm run lint, and npm run build.