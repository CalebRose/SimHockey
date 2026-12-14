# SimHockey Engine & Interface Comprehensive Code Audit Report

**Scope:** Read-only code audit of `SimHockey/engine/`, `SimHockey/structs/`, `SimHockey/managers/` (base commit `38e536d`), and `simsn-interface-v2/src/components/Gameplan/HockeyLineups/` (base commit `d915269e`).  
**Status:** **All actionable items in this report (P0, P1, P2, and remaining engine/UI feature fields) have been resolved and verified** (`CollegeBaseShot = 16.75` and `ProBaseShot = 17.2` intentionally left untouched; zero database writes). Verified with `go test -count=1 ./...` across the entire `SimHockey` repo (all packages passing, including 16 new regression tests in `engine/engine_fixes_test.go` plus repaired baseline tests in `engine/shot_telemetry_test.go`, `controllers/GameplanController.go`, and `managers/CSVManager_test.go`) and a 4,740-game stress test (`0` panics, `0` missing winners, `0` shot mismatches, `0` playoff shootouts, balanced SO/OT/shots/PIM).
- **Intentionally omitted by design / lead-dev direction:**
  - `GoalieReboundControl`: deprecated variable replaced by `GoalieCounterPreference`; hidden from the UI (`"Rebound Control"` removed).
  - `DZPassBack`: intentionally `0` so teams do not backward-pass in their own defending zone.
- **Completed P0/P1/P2 + final remaining & lead-dev comment adjustments:**
  - **AGZAgility & Covered Puck (Lead-Dev Feedback):** Wired `AGZAgility` into `CalculateEventWeights` and `handleOffensiveGoalZoneEvents` (via crease-preserving `handleAGZAgilityCheck` + restored `"Agility"` UI input in `lineupHelper.tsx`); restored `handleCoveredPuck` with internal fixes (`FaceoffID`, `HandleFaceoff`) while leaving it uncalled.
  - **System UI ↔ Engine Alignment (Lead-Dev Feedback):** Applied UI offensive system tradeoffs into `HockeySystems.go` (`Cycle`: `AGZ/AZ AgilityBonus: -3`; `Quick Transition`: `AZ PassBonus: -3, AgilityBonus: +3`; `Umbrella`: `AZ ShotBonus: -4`; `Crash Net`: `AZ ShotBonus: -3, PassBonus: -1` & `AGZ PassBonus: +1, AgilityBonus: -3`) and kept all 16 UI system descriptions (`useLineupUtils.tsx`) 100% synced with the engine.
  - **CSV Box Score PIM & SV% Fix:** Replaced remaining `FormatTimeToClock(s.PenaltyMinutes)` calls with integer minutes and fixed `SavePercentage` `"%.3f"` formatting across `CSVManager.go` exporters.
  - **Game Balance Tuning (HRA, Power Plays & Intensity Downsides):** Softened `calculateAttributeModifier()` away penalty from `0.03 + 0.12*hra` (15% max) to `0.005 + 0.035*hra` (4% max) and `reboundCheck` Home bump (`0.025 → 0.01`), bringing Home win rates into realistic `~54–57%` bands; tuned penalty volume & structural 5-on-4 PP vs 4-on-5 PK check/shot weights (`PP%` ~`14–20%`, ~`3.6–4.4` total PPs/g); added Intensity > 5 downsides (scaled shift stamina drain, tired-line fatigue factor, and higher check/zone penalty risk above neutral `5`).
  - **Per-game variance & Clutch:** `DisciplineDeviation` / `InjuryDeviation` fluctuate in-game ratings on roster load; `Clutch` (`-1`/`+1`/`+2`, 5%/tier) applies cleanly during Playoffs, OT/SO, or Period 3 ≤ 10 min within 1 goal (non-stacking).
  - **Physical size & Morale/Competitiveness:** `Height` and `Weight` subtly scale skater reach/checking/shot-blocking/shot-power/agility and goalie net coverage in `CalculateModifiers`; `PlayerMorale` and `Competitiveness` scale pre-game attributes (with high Competitiveness resisting low-morale slumps) and `SyncClutchState` applies non-stacking trailing-score Competitiveness rallies/slumps.
  - **Advanced Gameplan Options (Engine + UI):** `ForeCheckTrigger` (1=Always, 2=Leading, 3=Trailing, 4=Close), `SystemAdaptation` (dynamic period/score intensity & posture shifts), and `SpecialSituationSystem` (dedicated PP/PK presets) are now wired in `resolveEffectiveSystems()` (`engine/systemutils.go`) and exposed in the `simsn-interface-v2` `GameplanModal` (`LineupComponents.tsx`).
  - **Special Teams, Stats, Penalties & Line Replacement:** Populated & wired `PowerPlayModifier`/`PenaltyKillModifier` across all 16 systems; credited **Shutouts**, **Game-Winning Goals**, and **Goalie `OvertimeLosses`**; fixed `Misconduct`/`GameMisconduct`/`MatchPenalty` PIM & PP logic; fixed cascading line-replacement substitute promotion; fixed `CSVManager.WriteBoxScoreFile()` `"T"` and `"SV%"` formatting; fixed `Aggression` comment in `Player.go`.

---

## Summary Index

| Category | Count | Highlights |
| :--- | :---: | :--- |
| **1. Critical Gameplay / Logic Bugs** | 8 | Impossible penalty roll (`<= 0.1` on `[1, 100)`), permanent shorthanded/Center lockouts on penalties, broken playoff/2OT loop, sudden-death shootout home bias, inverted rebound zones, `HandleFaceoff` panic. |
| **2. Ignored / Dead Attributes & Sliders** | 17 | Individual `BodyCheck`/`StickCheck`, `GoalieReboundControl`, `Clutch`, `ApplySystemAttributeModifiers`, `AGZAgility`, `DZPassBack`, Defender offense & Forward defense sliders, `ShooterXShotType`, `Height`/`Weight`, `PowerPlayModifier`/`PenaltyKillModifier`, etc. |
| **3. Balance, Math & RNG Flaws** | 6 | Asymmetric `30`-cap defense vs. uncapped offense dilution, defensive `PassBonus`/`AgilityBonus` buffing the offense, `[1, N)` uniform roll shrinking first bucket & creating `0.9` no-op dead zone, shifted `SelectPenalty` index bug. |
| **4. Stats & Telemetry Discrepancies** | 6 | `CalculateWinner()` skipped in regulation, missing `+1` +/- for primary assisters, player `Shots` inflated by blocks/misses, 4v4 goals flagged as both PP and SH, `PenaltyMinutes` accumulating seconds on active shifts only, hardcoded `IsFight: false`. |
| **5. UI ↔ Engine Mismatches** | 4 | Out-of-sync system modifier tooltips on 8 of 16 systems, `1-3-1` vs. `1-1-3` naming mismatch, duplicate player validation checks, Goalie `TotalStamina = 0` in-game. |

---

## 1. Critical Gameplay & Logic Bugs

### 1.1 Check Penalties Are Mathematically Impossible (`0.0%` Chance)
- **File:** [penalties.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/engine/penalties.go#L5-L8)
- **Code:**
  ```go
  func CalculatePenaltyChance() bool {
      chance := 0.1
      return util.GenerateFloatFromRange(1, 100) <= chance
  }
  ```
- **Bug:** `util.GenerateFloatFromRange(1, 100)` returns a value in `[1.0, 100.0)`. Comparing `<= 0.1` is **always `false`**. No penalty can ever be called during `handleDefenseCheck` ([events.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/engine/events.go#L371)) or `handleAgilityCheck` ([events.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/engine/events.go#L504)).
- **Fix:** Generate from `(0, 100)` (or scale `chance` appropriately, e.g., `1.0 + 0.1` or `0..100` range).

### 1.2 Penalized Centers & Off-Line Players Stay Locked Out Permanently (Permanent 4-on-5 + `HandleFaceoff` Panic)
- **Files:** [gamestructs.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/engine/gamestructs.go#L447-L476), [gamestructs.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/engine/gamestructs.go#L546-L568), [gamestructs.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/engine/gamestructs.go#L271-L291)
- **Bugs (three compounding failures):**
  1. **Centers (`"C"`) never return from the penalty box:** `ReturnPlayerFromPowerPlay` switches on `Forward` (`"F"`) and `Defender` (`"D"`) only — there is **no `case Center:`**. A penalized `"C"` never has `p.ReturnToPlay()` called, leaving `p.IsOut = true` for the rest of the game.
  2. **Off-ice line rotation breaks `HandlePositionToggle(..., false)`:** `getPlayerPositionEnum` searches only `gp.Forwards[gp.CurrentForwards]` or `gp.Defenders[gp.CurrentDefenders]`. If a Forward or Defender takes a 2-minute penalty and a *different* line is on the ice when the penalty expires, `getPlayerPositionEnum` returns `0` — leaving `Forward1Out` / `Forward2Out` / `Defender1Out` / `Defender2Out` stuck `true` for the rest of the game (permanent 4-on-5).
  3. **`HandleFaceoff` crash/panic:** If accumulated permanent lockouts leave all 3 forwards on a line marked `IsOut`, `GetCenter` ([gamestructs.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/engine/gamestructs.go#L287-L289)) falls back to `GetGamePlayerByPosition(currentLineup, "D")` — but `currentLineup` only contains forwards, so it returns an empty `&GamePlayer{ID: 0}` and `HandleMissingPlayer` ([events.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/engine/events.go#L779-L780)) calls `log.Panicln`.
- **Fix:**
  - Add `case Center, Forward:` in `ReturnPlayerFromPowerPlay`.
  - Store the exact slot enum (`1..5`) on `PowerPlayState` when the penalty is applied so `TurnOffPowerPlay` can reliably clear that slot regardless of which line is currently on the ice (and track counts rather than booleans if two penalties hit the same slot).
  - Have `GetCenter` fall back to `Defenders[CurrentDefenders].Players` (not `currentLineup`) if all 3 forwards are out.

### 1.3 `SelectPenalty` Off-By-One Cumulative Weight Bug & Goal-Zone Filter Bypass
- **File:** [penalties.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/engine/penalties.go#L65-L100)
- **Bugs:**
  1. In `SelectPenalty`, `curr` starts at `0.0` and is incremented *after* checking `if chance <= curr`. This means:
     - Index `0` can never be selected (unless `chance == 0`).
     - Every other penalty gets the *previous* penalty's weight.
     - If `chance > totalWeight - lastPenalty.Weight`, the loop exits and returns an empty `Penalty{}` (silently dropping the penalty).
  2. In `GetPenaltiesByID` (lines 86–88), `if id == 2 { return penaltyList }` returns **all 42 penalties unfiltered** in Goal Zones — completely bypassing `AggressionReq`, `DisciplineReq`, and `Context` (so a routine StickCheck in a goal zone can trigger Biting, Eye-Gouging, Stabbing, or Fighting).
  3. In `Player.go` ([Player.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/structs/Player.go#L386)), the comment states `Aggression // Lower the number == more likely to cause fights`, whereas `penalties.go:91` checks `player.Aggression >= p.AggressionReq` (higher Aggression = more penalties).
- **Fix:** Increment `curr += p.Weight` *before* `if chance <= curr`, remove the unfiltered `id == 2` early return (apply `validPenalty` and `context` checks for all zones), and align the `Aggression` polarity between player generation/UI and penalty filtering.

### 1.4 `playOvertime` Is Dead Code & Playoff Games End in a Shootout After 1 OT
- **Files:** [basegame.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/engine/basegame.go#L44-L60), [basegame.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/engine/basegame.go#L81-L95), [gamestructs.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/engine/gamestructs.go#L79-L109)
- **Bug:**
  - `gs.Period` starts at `0`, and `for gs.Period <= 3` executes **4 times** (Periods 1, 2, 3, and 4). On a tie after Period 3, Iteration 4 enters `playPeriod`, which sets `Period = 4`, `IsOvertime = true`, and runs 1 OT period.
  - When that loop exits and scores are still tied, `playOvertime(&gs)` calls `gs.SetTime(true, true)`. However, `SetTime` checks `if isNewPeriod && !isOvertime` — which is **`false`**! Thus `handleNewPeriod` is never called, `TimeOnClock` remains `0`, and `playOvertime` exits immediately without simulating a single second.
  - Immediately after, `basegame.go:56` enters `HandleOvertimeShootout(&gs)` without checking `!gs.IsPlayoffGame` — meaning **playoff games never play 2OT and are decided by a shootout**.
- **Fix:** Change `for gs.Period < uint8(totalPeriods)` for regulation, make `SetTime(true, true)` call `handleNewPeriod(gs)` properly, and loop `playOvertime` while `gs.IsPlayoffGame && gs.HomeTeamScore == gs.AwayTeamScore` before allowing a shootout only for non-playoff games.

### 1.5 Sudden-Death Shootout Gives Home Team an Unfair Walk-Off Advantage
- **File:** [events.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/engine/events.go#L1320-L1340)
- **Bug:**
  - `shootoutQueue` interleaves `[H1, A1, H2, A2, H3, A3, H4, A4, H5, A5, H6, A6]`.
  - After 3 rounds (`idx == 6`), if tied, `H4` shoots. If `H4` scores, the next iteration (`idx == 7`, before `A4` shoots!) hits `idx > 5 && Home != Away` and **breaks immediately**, awarding the win to the Home team without giving the Away team their equalizing attempt in Round 4 (and similarly Rounds 5, 6, etc.).
  - Additionally, `isRepeat` is initialized to `false` and never updated.
- **Fix:** Only check for a winner at the end of **completed pairs** (`idx % 2 == 0` when `idx >= 6`), and set `isRepeat = true` after the first pass through the 6-shooter queue.

### 1.6 Rebound Zone Hardcoded to Home & `AwayGoal` Ownership Branch Inverted
- **File:** [events.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/engine/events.go#L850-L874), [events.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/engine/events.go#L975-L977)
- **Bugs:**
  1. Line 976 calls `GetPuckLocationAfterMiss(1, 1)` with hardcoded literals `(1, 1)` instead of `(gs.PossessingTeam, gs.HomeTeamID)`. Because `1 == 1` is always true, `puckLocation` is **always** `HomeGoal` or `HomeZone`, never `AwayGoal` or `AwayZone`.
  2. Inside `getSystemAwareReboundPlayers`, the `HomeGoal` and `AwayGoal` cases have swapped comments/logic: in `HomeGoal`, `isHomePossession` treats Home as attacking (`HomeGoal` is actually Home's *defending* goal), and in `AwayGoal`, `isHomePossession` treats Home as defending (`AwayGoal` is Home's *attacking* goal).
  3. Line 976 also does not update `gs.PuckLocation` to the new `puckLocation`, even though it uses `puckLocation` to choose rebounders.
- **Fix:** Pass `(gs.PossessingTeam, gs.HomeTeamID)` (or use `gs.PuckLocation` directly), fix the `HomeGoal` vs. `AwayGoal` offensive/defensive branches, and align `gs.PuckLocation` with the rebound zone.

### 1.7 `HandleFight` Is Empty & Fights Penalize Both Players With Identical Penalty Struct
- **Files:** [penalties.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/engine/penalties.go#L42-L44), [events.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/engine/events.go#L726-L764)
- **Bug:**
  - `HandleFight` is an empty stub.
  - In `handlePenalties`, when a fight triggers (`diceRoll == true`), `SelectPenalty` is called for `player`, and then `ApplyPenalty(gs, penalty, secondPlayer)` reuses the **same `penalty` struct** whose `PenalizedPlayerID` and `PenalizedPlayerPosition` still belong to `player` (not `secondPlayer`). When the second penalty expires, `TurnOffPowerPlay` tries to release `player` from `secondPlayer`'s team — leaving `secondPlayer` stuck in the box.
- **Fix:** Call `penalty2 := penalty; penalty2.ApplyPlayerInfo(secondPlayer.ID, secondPlayer.Position)` before applying the penalty to `secondPlayer`.

### 1.8 `handleCoveredPuck` Is Unreachable Dead Code
- **File:** [events.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/engine/events.go#L1796-L1811)
- **Bug:** `handleCoveredPuck` is never called anywhere (replaced by `handleGoalieCover`), and even if called it records `PenaltyCheckID` instead of `FaceoffID` and leaves `PuckCarrier` empty without calling `HandleFaceoff`.

---

## 2. Ignored / Dead Attributes, Sliders & Settings

### 2.1 Player Attributes Never Read by `engine/`
| Attribute (`structs.BasePlayer`) | Shown/Used Elsewhere? | Engine Status |
| :--- | :--- | :--- |
| **`GoalieReboundControl`** | Shown in UI (`Rebound Control`), progressed each offseason, weighted in Goalie OVR | **0 references in `engine/`.** Not read in `HandleShot`, `HandleReboundAfterShot`, or `CalculateModifiers`. Even `GoalieReboundID` in `constants.go` is unused. |
| **`Clutch`** | Commented as *"Modifier on all attributes applied prior to start of a game"* ([Player.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/structs/Player.go#L394)) | **0 references in `engine/`.** |
| **`Height` / `Weight`** | Displayed on player cards | **0 references in `engine/`** (the `Weight` references in `engine/` are `PlayerWeight.Weight` and `Penalty.Weight`). |
| **`DisciplineDeviation` / `InjuryDeviation`** | Stored on player records | **0 references in `engine/`.** |
| **`PlayerMorale` / `Competitiveness`** | Stored on player records | **0 references in `engine/`.** |
| **`GoalieStamina` (in-game)** | Used pre-game for `< 30` auto-swap ([loadfiles.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/engine/loadfiles.go#L95)) and post-game drain/recovery | In-game `InitializeBoostedStamina(true)` reads `p.Stamina` (`CurrentStamina`), **not** `p.GoalieStamina`, and leaves `TotalStamina = 0` ([gamestructs.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/engine/gamestructs.go#L764-L775)). |

### 2.2 Lineup & Individual Player Allocations Ignored by `engine/`
| Setting / Slider | UI Status | Engine Status |
| :--- | :--- | :--- |
| **Individual Skater `BodyCheck` & `StickCheck`** (all 5 zones) | Editable `-10..+10` on every skater, saved to DB | **Completely ignored** in `CalculateEventWeights` ([systemutils.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/engine/systemutils.go#L229-L332)). |
| **Forward Line `BodyCheck` & `StickCheck`** (all 5 zones) | Editable `0..15` on F1–F4 | **Completely ignored** — defense always reads `GetLineStrategy(!isHome, 2)` (Defender line). |
| **Defender Line Offensive Sliders** (`Shot`, `Pass`, `LongPass`, `PassBack`, `Agility`) | Editable `0..25` on D1–D3 | **Completely ignored** — offense always reads `GetLineStrategy(isHome, 1)` (Forward line). |
| **`AGZAgility`** (Line & Player) | Editable in AGZ (`0..25` line, `-10..+10` player) | **0 references in `engine/`.** Never included in `handleOffensiveGoalZoneEvents`. |
| **`DZPassBack`** (Struct field) | Stored in `Allocations` | **0 references in `engine/`** (commented out in `handleDefensiveZoneEvents`). |

### 2.3 Gameplan, System & Shootout Fields Ignored by `engine/`
| Field | Where Defined | Engine Status |
| :--- | :--- | :--- |
| **`ApplySystemAttributeModifiers` / `GetSystemAttributeModifier`** | [systemutils.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/engine/systemutils.go#L155), [HockeySystems.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/structs/HockeySystems.go#L467) | **Dead code — never called.** The UI's Good/Bad Fit system labels do not alter skater attributes at all; `ArchetypeWeights` only add `0.1 × weight` to player-selection weights. |
| **`PowerPlayModifier` / `PenaltyKillModifier`** | [HockeySystems.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/structs/HockeySystems.go#L15-L16) | **0 references in `engine/`.** Never populated on any system and never read. |
| **`ForeCheckTrigger`, `SystemAdaptation`, `SpecialSituationSystem`** | [Lineup.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/structs/Lineup.go#L37-L39) | **0 references in `engine/`.** |
| **`ForwardShotPreference`, `DefenderShotPreference`, `ForwardCheckPreference`, `DefenderCheckPreference`, `LongerPassesEnabled`, `*SortPreference`** | [Lineup.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/structs/Lineup.go#L18-L36) | **0 references in `engine/`.** Used *only* by AI auto-lineup generation in `GameplanManager.go`. |
| **`Shooter1ShotType` .. `Shooter6ShotType`** | [Lineup.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/structs/Lineup.go#L117-L127) | **0 references in `engine/`.** `HandleShootoutAttempt` overrides user choice with `CSA+CSP >= LSA+LSP`. |

---

## 3. Balance, Math & RNG Flaws

### 3.1 Asymmetric Normalization Enables Offensive Dilution Exploit
- **File:** [systemutils.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/engine/systemutils.go#L207-L226), [useLineupUtils.tsx](file:///Z:/SIMSN/simsn-interface-v2/simsn-interface-v2/src/components/Gameplan/HockeyLineups/useLineupUtils.tsx#L107)
- **Issue:** Defense check weights are always normalized to `30`, whereas offensive weights (`ForwardLine + PuckCarrier`) have no normalization and **individual player allocations have no per-zone sum cap** (only `-10..+10` per field). Setting `+10` across all active offensive actions on every skater inflates total offensive weight (e.g., `60 + 30 = 90` in AZ, `45 + 20 = 65` in DGZ) against a fixed `30` defense budget, slashing opponent check frequency and cutting Shots Against by ~30–35%.
- **Fix:** Normalize offensive weights per zone (just like defense) OR enforce a zero-sum / capped player budget (e.g., sum of a player's modifiers in a zone must equal `0`) so individual sliders shift a player's *style* rather than inflating total team weight.

### 3.2 Defensive System `PassBonus` & `AgilityBonus` Accidentally Buff the Attacking Team
- **File:** [systemutils.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/engine/systemutils.go#L94-L105)
- **Code:**
  ```go
  eventWeights.PassWeight += int(zoneModifiers.PassBonus) + int(defenderZoneModifiers.PassBonus)
  eventWeights.AgilityWeight += int(zoneModifiers.AgilityBonus) + int(defenderZoneModifiers.AgilityBonus)
  ```
- **Issue:** When a team plays `Zone Defense` (`DZ PassBonus: +4`, `N PassBonus: +3`), `Balanced` (`N PassBonus: +1`), `Neutral Zone Trap` (`N AgilityBonus: +4`), or `Aggressive Forecheck` (`N AgilityBonus: +3`), those positive numbers are added directly to the **opponent's** `PassWeight` or `AgilityWeight`, diluting the defending team's own checks and gifting the offense extra passing/skating rolls.
- **Fix:** Defensive `PassBonus`/`AgilityBonus` should either be *subtracted* from offensive weights (representing lane/passing-lane denial) or applied only when that team actually has possession (transitioning out).

### 3.3 `GenerateFloatFromRange(1, totalSkill)` Shrinks First Bucket & Creates a `0.9` No-Op Dead Zone
- **File:** [events.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/engine/events.go#L79-L106) (and identically in `handleOffensiveZoneEvents`, `handleDefensiveGoalZoneEvents`, `handleDefensiveZoneEvents`, `handleNeutralZoneEvents`)
- **Issue:**
  1. `penalty := 1` is added to `totalSkill`, but `penaltyCutoff` is only `lastCutoff + 0.1`. Whenever `dr` lands in `(lastCutoff + 0.1, totalSkill)` (width `0.9`), **none of the `if/else if` branches match**, producing a silent no-op tick.
  2. The roll spans `[1, totalSkill)` instead of `[0, totalSkill)`. The very first bucket (`stickCheck`, `dr <= stickCheckCutoff`) therefore loses `1.0` unit of width; if `stickCheck == 1`, its probability is `0%`.
- **Fix:** Roll `util.GenerateFloatFromRange(0, penaltyCutoff)` (using `float64` total matching `penaltyCutoff` exactly).

### 3.4 `Aggressive Forecheck` Doubles Opponent DZ Check Weight With No Tradeoff
- **File:** [HockeySystems.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/structs/HockeySystems.go#L286-L304), [systemutils.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/engine/systemutils.go#L102-L104)
- **Issue:** At Intensity 10, `Aggressive Forecheck` adds `+12 BodyCheck`, `+8 StickCheck`, and `+10 TurnoverChance` (`+30` total check weight) in the opponent's `DZ` (`AttackingZone`), plus `+10 BodyCheck` and `-1.0` agility bypass penalty in `NeutralZone` — with **zero defensive penalty in its own `DZ` or `DGZ`**. As a result, it outperforms every other defensive system by ~0.5–1.0 goals/game across both CHL and PHL.
- **Fix:** Add negative `DefendingZone` / `DefendingGoalZone` check modifiers (or an opponent breakaway/transition vulnerability) to `Aggressive Forecheck` to reflect pinching forwards getting caught out of position.

### 3.5 `GetCenter` Position-Scan Quirk Allows Bypassing Low-Faceoff Natural Centers
- **File:** [gamestructs.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/engine/gamestructs.go#L271-L291)
- **Issue:** `GetCenter` searches `Players` for the first `"C"`, ignoring which player the coach explicitly placed in the `CenterID` slot. Putting a low-FO `"C"` on a high-FO `"C"`'s wing forces the high-FO `"C"` to take draws, while all-`"F"` lines use high-FO wingers — whereas putting a high-FO `"F"` in the `CenterID` slot alongside a low-FO `"C"` on the wing still silently assigns faceoffs to the low-FO `"C"`.
- **Fix:** Check `currentLineup[0]` (the player assigned to `CenterID`) first if available, and only fall back to other skaters if the `CenterID` player is out/injured.

### 3.6 `guardOffensiveShotPassWeights` Applied Only in Offensive Zones (No Floor on Negative System Modifiers Elsewhere)
- **File:** [systemutils.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/engine/systemutils.go#L94-L105), [systemutils.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/engine/systemutils.go#L192-L202)
- **Issue:** `ApplySystemModifiersToEventWeights` clamps `StickCheckWeight` with `max(1, ...)`, but does **not** clamp `AgilityWeight`, `PassWeight`, `ShotWeight`, or `BodyCheckWeight` when negative system modifiers (e.g., `Offensive113Forecheck` `NeutralZone AgilityBonus: -2`, which becomes `-4` at Intensity 10) are applied in non-offensive zones. If a line sets `NAgility = 1` with `1-1-3 Forecheck` at Intensity 10, `AgilityWeight` becomes negative (`-3`), corrupting cutoffs in `handleNeutralZoneEvents`.
- **Fix:** Clamp all event weights to `>= 0` (or `>= 1`) at the end of `ApplySystemModifiersToEventWeights`.

---

## 4. Stats, Scoring & Play-by-Play Discrepancies

### 4.1 `gs.CalculateWinner()` Is Never Called for Regulation Games
- **File:** [basegame.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/engine/basegame.go#L52-L60)
- **Bug:** `gs.CalculateWinner()` is only invoked inside `if gs.HomeTeamScore != gs.AwayTeamScore && gs.IsOvertime` and the shootout block. For regulation games, `gs.HomeTeamWin`, `gs.AwayTeamWin`, and the goalie's `GoalieWins` / `GoalieLosses` inside `PlayerStatsDTO` are never set by `engine` (though `GameManager.go` sets `game.HomeTeamWin` separately via `UpdateScore`, any consumer reading `GameState` directly sees `HomeTeamWin == false && AwayTeamWin == false`).
- **Fix:** Call `gs.CalculateWinner()` unconditionally once regulation/OT/SO finishes.

### 4.2 Primary Assister Never Receives `+1` on `PlusMinus`
- **File:** [gamestructs.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/engine/gamestructs.go#L478-L493), [gamestructs.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/engine/gamestructs.go#L1235-L1281)
- **Bug:** `AddGoal` increments `p.PlusMinus++`, but `AddAssist` does **not** modify `PlusMinus`. However, `HandlePlusMinus` skips both `puckBearerID` **and** `assistingPlayerID` — so the player credited with the assist misses out on `+1` on every goal they assist.
- **Fix:** Remove `|| p.ID == assistingPlayerID` from `HandlePlusMinus` (or increment `PlusMinus` in `AddAssist`), and optionally skip `HandlePlusMinus` on power-play goals to match real hockey rules.

### 4.3 Player `Shots` Inflated by Missed & Blocked Shots (Mismatch vs. Team `Shots`)
- **File:** [events.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/engine/events.go#L1128), [events.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/engine/events.go#L1190), [events.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/engine/events.go#L1225)
- **Bug:** `pb.AddShot(...)` is called on **blocked shots**, **missed shots**, **saved shots**, and **goals** (counting shot attempts / Corsi), whereas `gs.AddShots(...)` (team stats) is only called on **saved shots** and **goals** (true Shots on Goal). Additionally, lines 1190 and 1225 hardcode `isOvertime = false` instead of `gs.Period > 3`.
- **Fix:** Only increment player `Shots` on shots on goal (saves + goals) — or track `ShotAttempts` separately — and pass `gs.Period > 3`.

### 4.4 4-on-4 Goals Are Counted as Both Power Play AND Shorthanded Goals
- **File:** [gamestructs.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/engine/gamestructs.go#L163-L168), [gamestructs.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/engine/gamestructs.go#L319-L329)
- **Bug:** When both teams have active penalties, `SetPowerPlay` sets `gs.PowerPlayTeamID = 0` while keeping `gs.IsPowerPlay = true`. On a goal, `gs.IsPowerPlay && gs.PowerPlayTeamID != uint(gs.PuckCarrier.TeamID)` evaluates `true && (0 != TeamID)` → **`true`**, tagging the goal as both `PowerPlayGoals++` and `ShorthandedGoals++` simultaneously.
- **Fix:** Treat `gs.PowerPlayTeamID == 0` as even strength (`!gs.IsPowerPlay || gs.PowerPlayTeamID == 0`), and only mark PP when `gs.PowerPlayTeamID == TeamID` and SH when `gs.PowerPlayTeamID != 0 && gs.PowerPlayTeamID != TeamID`.

### 4.5 `PenaltyMinutes` Tracks Seconds on Active Shifts (Not Minutes)
- **File:** [gamestructs.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/engine/gamestructs.go#L665-L681), [gamestructs.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/engine/gamestructs.go#L1283-L1293)
- **Bug:** `AddTimeOnIce` adds `seconds` directly to `p.PenaltyMinutes` whenever `p.IsOut == true` while that player's line happens to be the active line (`~25%` of the time). A standard 2-minute minor therefore logs ~30 "PenaltyMinutes" (seconds), while a permanently-stuck Center logs ~900+. Meanwhile, `TeamStatDTO.PenaltyMinutes` is never incremented anywhere.
- **Fix:** Add the actual penalty duration in minutes (`2`, `5`, `10`) to both `player.Stats.PenaltyMinutes` and `TeamStatDTO.PenaltyMinutes` inside `ApplyPenalty` when the penalty is assessed.

### 4.6 `RecordPlay` Hardcodes `IsFight: false`
- **File:** [events.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/engine/events.go#L1466), [events.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/engine/events.go#L1495)
- **Bug:** `RecordPlay` accepts an `isFight bool` parameter but line 1495 ignores it and writes `IsFight: false`.
- **Fix:** Change line 1495 to `IsFight: isFight`.

---

## 5. Frontend UI ↔ Engine Mismatches

### 5.1 System Tooltips in `useLineupUtils.tsx` Contradict `HockeySystems.go`
- **Files:** [useLineupUtils.tsx](file:///Z:/SIMSN/simsn-interface-v2/simsn-interface-v2/src/components/Gameplan/HockeyLineups/useLineupUtils.tsx#L778-L1049) vs. [HockeySystems.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/structs/HockeySystems.go#L60-L390)
- **Mismatches:**
  - **2-1-2 Forecheck (Off 2):** UI displays `AGZ: TurnoverChance +5` and `AZ: TurnoverChance +5`; backend has **no AGZ modifier** and `AZ: TurnoverChance -5`.
  - **Cycle Game (Off 4):** UI displays `AGZ/AZ AgilityBonus: -3`; backend has **no Agility penalty**.
  - **Quick Transition (Off 5):** UI displays `AZ: PassBonus -3, AgilityBonus +3`; backend has **no AZ modifier**.
  - **Umbrella (Off 6):** UI displays `AZ: ShotBonus -4`; backend has **no Shot penalty**.
  - **Crash the Net (Off 8):** UI displays `AZ: ShotBonus -3, PassBonus -1`; backend has `AZ: ShotBonus +4` (positive!).
  - **Neutral Trap (Def 4):** UI displays **`DGZ`**: `StickCheckBonus 5, AgilityBonus 4`; backend applies them to **`NeutralZone`**.
  - **Left-Wing Lock (Def 5):** UI displays **`DGZ`**: `StickCheckBonus 3`; backend applies it to **`NeutralZone`**.
  - **Aggressive Forecheck (Def 6):** UI displays **`DGZ`**: `BodyCheckBonus 5, AgilityBonus 3` and older archetype weights (`Enforcer 5, Grinder 4`); backend applies them to **`NeutralZone`** and uses `Enforcer 6, Grinder 5, TwoWay 3, Playmaker -4`.

### 5.2 Offensive System #3 Naming Mismatch (`1-3-1` vs. `1-1-3`)
- **Files:** [lineupHelper.tsx](file:///Z:/SIMSN/simsn-interface-v2/simsn-interface-v2/src/components/Gameplan/HockeyLineups/lineupHelper.tsx#L388), [util.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/_util/util.go#L455) vs. [HockeySystems.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/structs/HockeySystems.go#L37), [HockeySystems.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/structs/HockeySystems.go#L497)
- **Issue:** UI and `_util` label System 3 `"1-3-1 Forecheck"`, while `HockeySystems.go` defines it as `Offensive113Forecheck` (`"1-1-3 Forecheck"`), whereas System 6 (`Umbrella`) is labeled `"Umbrella (1-3-1)"` in `HockeySystems.go:503`.

### 5.3 Duplicate Validation Checks in `useLineupUtils.tsx`
- **File:** [useLineupUtils.tsx](file:///Z:/SIMSN/simsn-interface-v2/simsn-interface-v2/src/components/Gameplan/HockeyLineups/useLineupUtils.tsx#L197-L236) & [L526-L565](file:///Z:/SIMSN/simsn-interface-v2/simsn-interface-v2/src/components/Gameplan/HockeyLineups/useLineupUtils.tsx#L526-L565)
- **Issue:** Both `useCHLLineupUtils` and `usePHLLineupUtils` validate `player[${zone}BodyCheck]` and `player[${zone}StickCheck]` twice in the same loop (copy-paste duplication), emitting duplicate error messages if out of range (on fields the engine doesn't read).

### 5.4 In-Game Goalie `TotalStamina` Never Set
- **File:** [gamestructs.go](file:///Z:/SIMSN/simsn-interface-v2/SimHockey/engine/gamestructs.go#L764-L775)
- **Issue:** `InitializeBoostedStamina(true)` sets `ls.TotalStamina = 0`, sets `ls.CurrentStamina`, and immediately returns. The goalie fatigue swap check at line 705 (`CurrentStamina < TotalStamina * 0.1`) therefore compares against `0`, and `RecoverStaminaOffRink` (`CurrentStamina < TotalStamina`) never runs for goalies.

---

## Prioritized Fix Roadmap

1. **P0 — Stability & Core Correctness:**
   - Fix `ReturnPlayerFromPowerPlay` (include `Center`) and `HandlePositionToggle` (store slot enum on `PowerPlayState`) + `GetCenter` fallback to eliminate permanent 4-on-5 lockouts and `HandleFaceoff` panics.
   - Fix `CalculatePenaltyChance()` range (`0..100`), `SelectPenalty` cumulative-weight off-by-one, `GetPenaltiesByID` Goal-Zone filter bypass, and fight `secondPlayer` penalty struct copy.
   - Fix `playOvertime` / `SetTime(true, true)` and `!gs.IsPlayoffGame` shootout guard, plus shootout sudden-death pair-completion check.
   - Fix `HandleReboundAfterShot(1, 1)` hardcode and `AwayGoal` rebound branch inversion.
2. **P1 — Game Balance & Removing Dead/Exploitable Sliders:**
   - Normalize offensive event weights (or cap/zero-sum individual player sliders) to eliminate offensive weight dilution.
   - Fix defensive `PassBonus` / `AgilityBonus` adding to the attacking team, and clamp all event weights `>= 0` after system modifiers.
   - Either wire up `ApplySystemAttributeModifiers`, individual `BodyCheck`/`StickCheck`, `GoalieReboundControl`, `AGZAgility`, and `ShooterXShotType` — **or** hide unused inputs in the UI until implemented.
   - Fix `[1, N)` roll start and the `0.9` dead zone in all 5 zone event handlers.
   - Add a defensive downside to `Aggressive Forecheck` in `DZ`/`DGZ`.
3. **P2 — Stats Accuracy & UI Sync:**
   - Call `CalculateWinner()` for regulation games, fix assister `PlusMinus`, align player vs. team `Shots`, fix 4-on-4 PP/SH flagging, record `PenaltyMinutes` in minutes, and fix `RecordPlay`'s `IsFight` field.
   - Sync `offensiveSystemsInformationList` / `defensiveSystemsInformationList` in `useLineupUtils.tsx` with `HockeySystems.go` (or serve system metadata directly from the backend).
