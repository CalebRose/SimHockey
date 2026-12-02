#!/usr/bin/env python3
"""
Hockey Game Data Analyzer

This script analyzes hockey game data from CSV files in test_results folders.
It generates comprehensive statistics including player position analysis,
team system effectiveness, and passing statistics.
"""

import pandas as pd
import os
import glob
import sys
from pathlib import Path
from typing import Dict, List, Tuple, Optional
import re

class HockeyAnalyzer:
    def __init__(self, test_results_path: str, output_path: str):
        """Initialize the analyzer with input and output paths."""
        self.test_results_path = Path(test_results_path)
        self.output_path = Path(output_path)
        self.output_path.mkdir(exist_ok=True)
        
        # Data containers
        self.position_stats = {
            'goals': {},
            'shots': {},
            'assists': {},
            'penalty_minutes': {}
        }
        
        self.system_stats = {
            'offensive_wins': {},
            'offensive_losses': {},
            'defensive_wins': {},
            'defensive_losses': {},
            'offensive_goals': {},
            'offensive_shots': {}
        }
        
        self.passing_stats = {
            'total_passes': 0,
            'successful_passes': 0,
            'long_passes': 0,
            'successful_long_passes': 0,
            'system_passes': {},
            'system_defense_passes': {},
            'team_passes': {}
        }

        self.team_shot_stats = {}
        
        # New system-based analysis containers
        self.event_analysis = {
            'system_events': {},  # Events by off/def system combination
            'offensive_system_passes': {},  # Pass success by offensive system
            'position_shots_by_system': {},  # Shots by position by offensive system
            'goals_by_offensive_system': {}  # Goals by offensive system
        }
        
        # System usage tracking for normalization
        self.system_usage = {
            'offensive_system_games': {},  # Track how many games each offensive system was used
            'defensive_system_games': {},  # Track how many games each defensive system was used
            'offensive_system_teams': {},  # Track how many teams used each offensive system
            'defensive_system_teams': {}   # Track how many teams used each defensive system
        }
        
        # Game data storage
        self.games_data = []
        
        # Injury tracking
        self.injury_stats = {
            'total_injuries': 0,
            'injuries_by_type': {},
            'injuries_by_severity': {},
            'injuries_by_event': {},
            'injuries_per_game': [],
            'injuries_by_position': {},
            'games_with_injuries': 0,
            'games_without_injuries': 0
        }
        
        # Detailed injury records - stores each individual injury
        self.detailed_injury_records = []
        
    def analyze_folder(self, folder_path: str) -> None:
        """Analyze all games in a specific test folder."""
        folder = Path(folder_path)
        if not folder.exists():
            print(f"Warning: Folder {folder} does not exist")
            return
            
        print(f"Analyzing folder: {folder.name}")
        
        # Get all box score and play-by-play files
        box_score_files = list(folder.glob("*_box_score.csv"))
        play_by_play_files = list(folder.glob("*_play_by_play.csv"))
        
        print(f"Found {len(box_score_files)} box score files and {len(play_by_play_files)} play-by-play files")
        
        # Process each game
        for box_file in box_score_files:
            # Find corresponding play-by-play file
            base_name = box_file.name.replace("_box_score.csv", "")
            pbp_file = folder / f"{base_name}_play_by_play.csv"
            
            if pbp_file.exists():
                self.analyze_game(box_file, pbp_file)
            else:
                print(f"Warning: No play-by-play file found for {box_file.name}")
    
    def analyze_game(self, box_file: Path, pbp_file: Path) -> None:
        """Analyze a single game's box score and play-by-play data."""
        try:
            # Read files with flexible parsing for box score
            # Box score files have mixed column structures, so read as text first
            with open(box_file, 'r') as f:
                lines = f.readlines()
            
            pbp_df = pd.read_csv(pbp_file)
            
            # Extract game info and team systems
            game_info = self.extract_game_info_from_lines(lines)
            if not game_info:
                print(f"Warning: Could not extract game info from {box_file.name}")
                return
                
            self.games_data.append(game_info)
            
            # Track system usage for normalization
            self.track_system_usage(game_info)
            
            # Analyze box score data
            self.analyze_box_score_from_lines(lines, game_info)
            
            # Analyze play-by-play data
            self.analyze_play_by_play(pbp_df, game_info)

            # Analyze shot bonus telemetry
            shot_telemetry_file = box_file.with_name(
                box_file.name.replace("_box_score.csv", "_shot_telemetry.csv")
            )
            if shot_telemetry_file.exists():
                shot_df = pd.read_csv(shot_telemetry_file)
                self.analyze_shot_telemetry(shot_df)
            
        except Exception as e:
            print(f"Error analyzing {box_file.name}: {e}")

    def analyze_shot_telemetry(self, shot_df: pd.DataFrame) -> None:
        """Track shot outcomes and passing-based shot bonuses by team."""
        for _, shot in shot_df.iterrows():
            if 'is_shootout' in shot and pd.notna(shot['is_shootout']):
                if str(shot['is_shootout']).lower() == 'true':
                    continue

            team_name = ""
            if 'team_name' in shot and pd.notna(shot['team_name']):
                team_name = str(shot['team_name']).strip()
            if not team_name:
                team_id = shot.get('team_id', 0)
                team_name = f"Team ID {int(team_id)}" if pd.notna(team_id) else "Unknown Team"

            if team_name not in self.team_shot_stats:
                self.team_shot_stats[team_name] = {
                    'total_shots': 0,
                    'goals': 0,
                    'saved': 0,
                    'missed': 0,
                    'blocked': 0,
                    'assisted_goals': 0,
                    'unassisted_goals': 0,
                    'shot_bonuses': [],
                    'momentum': [],
                    'consecutive_passes': [],
                    'bonus_bins': {
                        '0': 0,
                        '0-0.25': 0,
                        '0.25-0.5': 0,
                        '0.5-1': 0,
                        '1-1.5': 0,
                        '>1.5': 0
                    },
                    'pass_bins': {
                        '0_passes': 0,
                        '1_pass': 0,
                        '2_passes': 0,
                        '3_passes': 0,
                        '4_plus_passes': 0
                    }
                }

            stats = self.team_shot_stats[team_name]
            stats['total_shots'] += 1
            outcome = str(shot.get('outcome', '')).lower()
            outcome_key = 'goals' if outcome == 'goal' else outcome
            if outcome_key in stats:
                stats[outcome_key] += 1

            assister_id = shot.get('credited_assister_id', "")
            if outcome == 'goal':
                if pd.notna(assister_id) and str(assister_id).strip():
                    stats['assisted_goals'] += 1
                else:
                    stats['unassisted_goals'] += 1

            consecutive_passes = shot.get('consecutive_passes', 0)
            try:
                consecutive_passes = int(consecutive_passes) if pd.notna(consecutive_passes) else 0
            except (TypeError, ValueError):
                consecutive_passes = 0

            if consecutive_passes == 0:
                stats['pass_bins']['0_passes'] += 1
            elif consecutive_passes == 1:
                stats['pass_bins']['1_pass'] += 1
            elif consecutive_passes == 2:
                stats['pass_bins']['2_passes'] += 1
            elif consecutive_passes == 3:
                stats['pass_bins']['3_passes'] += 1
            else:
                stats['pass_bins']['4_plus_passes'] += 1

            momentum = shot.get('momentum', None)
            if pd.notna(momentum):
                stats['momentum'].append(float(momentum))

            stats['consecutive_passes'].append(consecutive_passes)

            shot_bonus = shot.get('shot_bonus', None)
            if pd.notna(shot_bonus):
                shot_bonus = float(shot_bonus)
                stats['shot_bonuses'].append(shot_bonus)
                if shot_bonus <= 0:
                    stats['bonus_bins']['0'] += 1
                elif shot_bonus <= 0.25:
                    stats['bonus_bins']['0-0.25'] += 1
                elif shot_bonus <= 0.5:
                    stats['bonus_bins']['0.25-0.5'] += 1
                elif shot_bonus <= 1:
                    stats['bonus_bins']['0.5-1'] += 1
                elif shot_bonus <= 1.5:
                    stats['bonus_bins']['1-1.5'] += 1
                else:
                    stats['bonus_bins']['>1.5'] += 1
    
    def track_system_usage(self, game_info: Dict) -> None:
        """Track system usage for normalization purposes."""
        # Track offensive systems
        home_off = game_info.get('home_offensive_system', 'Unknown')
        away_off = game_info.get('away_offensive_system', 'Unknown')
        
        if home_off != 'Unknown':
            if home_off not in self.system_usage['offensive_system_games']:
                self.system_usage['offensive_system_games'][home_off] = 0
                self.system_usage['offensive_system_teams'][home_off] = set()
            self.system_usage['offensive_system_games'][home_off] += 1
            self.system_usage['offensive_system_teams'][home_off].add(game_info.get('home_team', 'Unknown'))
        
        if away_off != 'Unknown':
            if away_off not in self.system_usage['offensive_system_games']:
                self.system_usage['offensive_system_games'][away_off] = 0
                self.system_usage['offensive_system_teams'][away_off] = set()
            self.system_usage['offensive_system_games'][away_off] += 1
            self.system_usage['offensive_system_teams'][away_off].add(game_info.get('away_team', 'Unknown'))
        
        # Track defensive systems
        home_def = game_info.get('home_defensive_system', 'Unknown')
        away_def = game_info.get('away_defensive_system', 'Unknown')
        
        if home_def != 'Unknown':
            if home_def not in self.system_usage['defensive_system_games']:
                self.system_usage['defensive_system_games'][home_def] = 0
                self.system_usage['defensive_system_teams'][home_def] = set()
            self.system_usage['defensive_system_games'][home_def] += 1
            self.system_usage['defensive_system_teams'][home_def].add(game_info.get('home_team', 'Unknown'))
        
        if away_def != 'Unknown':
            if away_def not in self.system_usage['defensive_system_games']:
                self.system_usage['defensive_system_games'][away_def] = 0
                self.system_usage['defensive_system_teams'][away_def] = set()
            self.system_usage['defensive_system_games'][away_def] += 1
            self.system_usage['defensive_system_teams'][away_def].add(game_info.get('away_team', 'Unknown'))

    def extract_game_info_from_lines(self, lines: List[str]) -> Optional[Dict]:
        """Extract game information from raw CSV lines."""
        try:
            if len(lines) < 3:
                return None
            
            # Parse header and team data
            header_parts = lines[0].strip().split(',')
            home_parts = lines[1].strip().split(',')
            away_parts = lines[2].strip().split(',')
            
            # Determine winner from final scores
            home_score = int(home_parts[5]) if len(home_parts) > 5 and home_parts[5].isdigit() else 0
            away_score = int(away_parts[5]) if len(away_parts) > 5 and away_parts[5].isdigit() else 0
            
            game_info = {
                'home_team': home_parts[0] if len(home_parts) > 0 else "Unknown",
                'away_team': away_parts[0] if len(away_parts) > 0 else "Unknown",
                'home_score': home_score,
                'away_score': away_score,
                'home_offensive_system': home_parts[6] if len(home_parts) > 6 else "Unknown",
                'home_defensive_system': home_parts[7] if len(home_parts) > 7 else "Unknown",
                'away_offensive_system': away_parts[6] if len(away_parts) > 6 else "Unknown",
                'away_defensive_system': away_parts[7] if len(away_parts) > 7 else "Unknown",
                'winner': 'home' if home_score > away_score else 'away'
            }
            
            return game_info
            
        except Exception as e:
            print(f"Error extracting game info from lines: {e}")
            return None
    
    def analyze_box_score_from_lines(self, lines: List[str], game_info: Dict) -> None:
        """Analyze box score data from raw CSV lines."""
        try:
            current_team = None
            in_injury_section = False
            game_injuries = 0
            
            for i, line in enumerate(lines):
                line = line.strip()
                if not line:
                    continue
                    
                parts = line.split(',')
                
                # Detect sections
                if line == "Home Team":
                    current_team = 'home'
                    in_injury_section = False
                    continue
                elif line == "Away Team":
                    current_team = 'away'
                    in_injury_section = False
                    continue
                elif line == "Injury Report":
                    in_injury_section = True
                    print(f"Found injury report section in {game_info.get('home_team', 'Unknown')} vs {game_info.get('away_team', 'Unknown')}")
                    continue
                elif line.startswith("Position,Name") or line.startswith("Team,"):
                    continue  # Skip header rows
                
                # Process injury data
                if in_injury_section and len(parts) >= 4:
                    position = parts[0].strip()
                    player_name = parts[1].strip() if len(parts) > 1 else 'Unknown'
                    team_name = parts[2].strip() if len(parts) > 2 else 'Unknown'
                    injury_type = parts[3].strip() if len(parts) > 3 else ""
                    severity = parts[4].strip() if len(parts) > 4 else "Unknown"
                    recovery_days = parts[5].strip() if len(parts) > 5 else "0"
                    
                    # Debug: Print box score injury parsing - only process real injuries
                    if (injury_type and 
                        injury_type.lower() not in ["injury", "", "unknown", "none"] and 
                        position.lower() not in ["position", "", "unknown"] and
                        player_name.lower() not in ["", "unknown", "name"] and
                        not (player_name == 'Unknown' and team_name == 'Unknown' and severity == "Unknown")):
                        print(f"Box score injury found: {player_name} ({position}, {team_name}) - {injury_type} ({severity}) - {recovery_days} days")
                        self.track_injury(injury_type, severity, position, player_name, team_name, recovery_days, game_info)
                        game_injuries += 1
                    continue
                
                # Process player stats
                if current_team and not in_injury_section and len(parts) > 5:
                    position = parts[0].strip()
                    
                    # Skip empty or header positions
                    if not position or position in ['Position', 'Team']:
                        continue
                    
                    # Process skater stats (longer rows)
                    if len(parts) >= 13:  # Skater row has 13+ columns
                        self.process_skater_stats_from_parts(parts, position, current_team, game_info)
            
            # Track game injury statistics
            self.injury_stats['injuries_per_game'].append(game_injuries)
            if game_injuries > 0:
                self.injury_stats['games_with_injuries'] += 1
            else:
                self.injury_stats['games_without_injuries'] += 1
                    
        except Exception as e:
            print(f"Error analyzing box score from lines: {e}")
    
    def process_skater_stats_from_parts(self, parts: List[str], position: str, team: str, game_info: Dict) -> None:
        """Process individual skater statistics from CSV parts."""
        try:
            # New box scores contain an archetype column between position and name.
            # Old box scores remain supported as a fallback.
            if len(parts) >= 14:
                goals_index, assists_index = 3, 4
                pim_index, shots_index = 7, 10
            else:
                goals_index, assists_index = 2, 3
                pim_index, shots_index = 6, 9

            goals = int(parts[goals_index]) if len(parts) > goals_index and parts[goals_index].isdigit() else 0
            assists = int(parts[assists_index]) if len(parts) > assists_index and parts[assists_index].isdigit() else 0
            pim_str = parts[pim_index] if len(parts) > pim_index else "00:00"
            shots = int(parts[shots_index]) if len(parts) > shots_index and parts[shots_index].isdigit() else 0
            
            # Parse penalty minutes (format: MM:SS)
            pim = self.parse_time_to_minutes(pim_str)
            
            # Normalize position
            pos = self.normalize_position(position)
            
            # Update position stats
            self.update_position_stat('goals', pos, goals)
            self.update_position_stat('assists', pos, assists)
            self.update_position_stat('shots', pos, shots)
            self.update_position_stat('penalty_minutes', pos, pim)
            
            # Update system stats for goals and shots
            offensive_system = game_info[f'{team}_offensive_system']
            self.update_system_stat('offensive_goals', offensive_system, goals)
            self.update_system_stat('offensive_shots', offensive_system, shots)
            
        except Exception as e:
            print(f"Error processing skater stats from parts: {e}")

    def extract_game_info(self, box_df: pd.DataFrame, pbp_df: pd.DataFrame) -> Optional[Dict]:
        """Extract game information including teams and systems."""
        try:
            # Get team info from first few rows
            if len(box_df) < 3:
                return None
                
            # Extract team names and systems from the header
            header_row = box_df.iloc[0] if not box_df.empty else None
            home_row = box_df.iloc[1] if len(box_df) > 1 else None
            away_row = box_df.iloc[2] if len(box_df) > 2 else None
            
            if header_row is None or home_row is None or away_row is None:
                return None
            
            # Determine winner from final scores
            home_score = int(home_row.iloc[5]) if pd.notna(home_row.iloc[5]) else 0
            away_score = int(away_row.iloc[5]) if pd.notna(away_row.iloc[5]) else 0
            
            game_info = {
                'home_team': str(home_row.iloc[0]) if pd.notna(home_row.iloc[0]) else "Unknown",
                'away_team': str(away_row.iloc[0]) if pd.notna(away_row.iloc[0]) else "Unknown",
                'home_score': home_score,
                'away_score': away_score,
                'home_offensive_system': str(home_row.iloc[6]) if len(home_row) > 6 and pd.notna(home_row.iloc[6]) else "Unknown",
                'home_defensive_system': str(home_row.iloc[7]) if len(home_row) > 7 and pd.notna(home_row.iloc[7]) else "Unknown",
                'away_offensive_system': str(away_row.iloc[6]) if len(away_row) > 6 and pd.notna(away_row.iloc[6]) else "Unknown",
                'away_defensive_system': str(away_row.iloc[7]) if len(away_row) > 7 and pd.notna(away_row.iloc[7]) else "Unknown",
                'winner': 'home' if home_score > away_score else 'away'
            }
            
            return game_info
            
        except Exception as e:
            print(f"Error extracting game info: {e}")
            return None
    
    def analyze_box_score(self, box_df: pd.DataFrame, game_info: Dict) -> None:
        """Analyze box score data for player statistics."""
        try:
            current_team = None
            
            for idx, row in box_df.iterrows():
                # Skip header rows and empty rows
                if pd.isna(row.iloc[0]) or row.iloc[0] in ['Team', 'Position', 'Home Team', 'Away Team']:
                    if row.iloc[0] == 'Home Team':
                        current_team = 'home'
                    elif row.iloc[0] == 'Away Team':
                        current_team = 'away'
                    continue
                
                # Process player stats
                if current_team and len(row) > 5:
                    position = str(row.iloc[0]) if pd.notna(row.iloc[0]) else ""
                    
                    # Skip goalie stats row headers
                    if position in ['Position'] or position == "" or pd.isna(position):
                        continue
                    
                    # Process skater stats
                    if len(row) > 12:  # Skater row
                        self.process_skater_stats(row, position, current_team, game_info)
                    
        except Exception as e:
            print(f"Error analyzing box score: {e}")
    
    def process_skater_stats(self, row: pd.Series, position: str, team: str, game_info: Dict) -> None:
        """Process individual skater statistics."""
        try:
            # Extract stats (assuming standard format)
            goals = int(row.iloc[2]) if pd.notna(row.iloc[2]) and str(row.iloc[2]).isdigit() else 0
            assists = int(row.iloc[3]) if pd.notna(row.iloc[3]) and str(row.iloc[3]).isdigit() else 0
            pim_str = str(row.iloc[6]) if pd.notna(row.iloc[6]) else "00:00"
            shots = int(row.iloc[9]) if pd.notna(row.iloc[9]) and str(row.iloc[9]).isdigit() else 0
            
            # Parse penalty minutes (format: MM:SS)
            pim = self.parse_time_to_minutes(pim_str)
            
            # Normalize position
            pos = self.normalize_position(position)
            
            # Update position stats
            self.update_position_stat('goals', pos, goals)
            self.update_position_stat('assists', pos, assists)
            self.update_position_stat('shots', pos, shots)
            self.update_position_stat('penalty_minutes', pos, pim)
            
            # Update system stats for goals and shots
            offensive_system = game_info[f'{team}_offensive_system']
            self.update_system_stat('offensive_goals', offensive_system, goals)
            self.update_system_stat('offensive_shots', offensive_system, shots)
            
        except Exception as e:
            print(f"Error processing skater stats: {e}")
    
    def analyze_play_by_play(self, pbp_df: pd.DataFrame, game_info: Dict) -> None:
        """Analyze play-by-play data for passing and system effectiveness."""
        try:
            team_abbreviation_map = {}
            for _, faceoff_row in pbp_df.iterrows():
                faceoff_event = str(faceoff_row.get('Event', ''))
                faceoff_outcome = str(faceoff_row.get('Outcome', ''))
                faceoff_team = str(faceoff_row.get('PossessingTeam', ''))
                if faceoff_event == 'Faceoff' and faceoff_outcome == 'Home Faceoff Win':
                    team_abbreviation_map[faceoff_team] = game_info['home_team']
                elif faceoff_event == 'Faceoff' and faceoff_outcome == 'Away Faceoff Win':
                    team_abbreviation_map[faceoff_team] = game_info['away_team']

            mapped_teams = set(team_abbreviation_map.values())
            if len(mapped_teams) == 1:
                unmapped_team = next(
                    (
                        team_code for team_code in pbp_df['PossessingTeam'].dropna().unique()
                        if team_code not in team_abbreviation_map
                    ),
                    None
                )
                if unmapped_team:
                    mapped_team = next(iter(mapped_teams))
                    opposite_team = (
                        game_info['away_team']
                        if mapped_team == game_info['home_team']
                        else game_info['home_team']
                    )
                    team_abbreviation_map[unmapped_team] = opposite_team

            self._team_abbreviation_map = team_abbreviation_map
            for idx, row in pbp_df.iterrows():
                event = str(row['Event']) if 'Event' in row and pd.notna(row['Event']) else ""
                outcome = str(row['Outcome']) if 'Outcome' in row and pd.notna(row['Outcome']) else ""
                zone = str(row['Zone']) if 'Zone' in row and pd.notna(row['Zone']) else ""
                possessing_team = str(row['PossessingTeam']) if 'PossessingTeam' in row and pd.notna(row['PossessingTeam']) else ""
                notes = str(row['Notes']) if 'Notes' in row and pd.notna(row['Notes']) else ""
                
                # Note: Injury tracking now handled through box score analysis only
                # Play-by-play injury tracking disabled since box score has proper injury reporting
                
                # Extract system information from play-by-play if available
                home_off_sys = str(row['Home_Offensive_System']) if 'Home_Offensive_System' in row and pd.notna(row['Home_Offensive_System']) else game_info.get('home_offensive_system', 'Unknown')
                home_def_sys = str(row['Home_Defensive_System']) if 'Home_Defensive_System' in row and pd.notna(row['Home_Defensive_System']) else game_info.get('home_defensive_system', 'Unknown')
                away_off_sys = str(row['Away_Offensive_System']) if 'Away_Offensive_System' in row and pd.notna(row['Away_Offensive_System']) else game_info.get('away_offensive_system', 'Unknown')
                away_def_sys = str(row['Away_Defensive_System']) if 'Away_Defensive_System' in row and pd.notna(row['Away_Defensive_System']) else game_info.get('away_defensive_system', 'Unknown')
                
                # Determine which team's systems are active
                team_type = 'home' if possessing_team in [game_info['home_team'], 'HOME'] else 'away'
                active_off_system = home_off_sys if team_type == 'home' else away_off_sys
                active_def_system = away_def_sys if team_type == 'home' else home_def_sys  # Opposing team's defense
                
                # Analyze events by system combination
                self.analyze_event_by_systems(event, outcome, active_off_system, active_def_system)
                
                # Analyze passing plays - handle all pass types
                if "Pass Check" in event:
                    is_long_pass = (event == "Long Pass Check")
                    self.analyze_passing_play_enhanced(row, outcome, zone, possessing_team, active_off_system, game_info, is_long_pass)
                
                # Analyze shots by system and position
                if "Shot" in event:
                    self.analyze_shot_by_system(event, outcome, notes, active_off_system)
                
                # Analyze goals by system
                if "Goal" in outcome or "goal" in outcome.lower():
                    self.analyze_goal_by_system(notes, active_off_system)
                
            # Update system win/loss stats
            self.update_system_wins_losses(game_info)
            
        except Exception as e:
            print(f"Error analyzing play-by-play: {e}")
    
    def analyze_passing_play(self, row: pd.Series, outcome: str, zone: str, possessing_team: str, game_info: Dict, is_long_pass: bool = False) -> None:
        """Analyze individual passing plays."""
        self.passing_stats['total_passes'] += 1
        
        # Determine if pass was successful
        successful = outcome in ["Received Pass", "Pass Received"]
        if successful:
            self.passing_stats['successful_passes'] += 1
        
        # Track by team systems - do this early so we have the variables
        team_type = 'home' if possessing_team in [game_info['home_team'], 'HOME'] else 'away'
        offensive_system = game_info[f'{team_type}_offensive_system']
        defensive_system = game_info[f'{team_type}_defensive_system']
        
        # Track long passes (now passed as parameter based on event type)
        if is_long_pass:
            self.passing_stats['long_passes'] += 1
            if successful:
                self.passing_stats['successful_long_passes'] += 1
        
        # Update system passing stats
        if offensive_system not in self.passing_stats['system_passes']:
            self.passing_stats['system_passes'][offensive_system] = {'total': 0, 'successful': 0, 'long': 0, 'successful_long': 0}
        
        self.passing_stats['system_passes'][offensive_system]['total'] += 1
        if successful:
            self.passing_stats['system_passes'][offensive_system]['successful'] += 1
        
        # Track long passes by system
        if is_long_pass:
            self.passing_stats['system_passes'][offensive_system]['long'] += 1
            if successful:
                self.passing_stats['system_passes'][offensive_system]['successful_long'] += 1
        
        # Track defensive system pass defense
        if not successful:  # Pass was defended/intercepted
            if defensive_system not in self.passing_stats['system_defense_passes']:
                self.passing_stats['system_defense_passes'][defensive_system] = {'defended': 0, 'total_against': 0}
            self.passing_stats['system_defense_passes'][defensive_system]['defended'] += 1
        
        # Always count total passes against each defensive system
        if defensive_system not in self.passing_stats['system_defense_passes']:
            self.passing_stats['system_defense_passes'][defensive_system] = {'defended': 0, 'total_against': 0}
        self.passing_stats['system_defense_passes'][defensive_system]['total_against'] += 1
    
    def analyze_event_by_systems(self, event: str, outcome: str, off_system: str, def_system: str) -> None:
        """Analyze events based on offensive/defensive system combinations."""
        system_combo = f"{off_system} vs {def_system}"
        
        if system_combo not in self.event_analysis['system_events']:
            self.event_analysis['system_events'][system_combo] = {}
        
        if event not in self.event_analysis['system_events'][system_combo]:
            self.event_analysis['system_events'][system_combo][event] = {'total': 0, 'outcomes': {}}
        
        self.event_analysis['system_events'][system_combo][event]['total'] += 1
        
        if outcome not in self.event_analysis['system_events'][system_combo][event]['outcomes']:
            self.event_analysis['system_events'][system_combo][event]['outcomes'][outcome] = 0
        self.event_analysis['system_events'][system_combo][event]['outcomes'][outcome] += 1
    
    def analyze_passing_play_enhanced(self, row: pd.Series, outcome: str, zone: str, possessing_team: str, off_system: str, game_info: Dict, is_long_pass: bool = False) -> None:
        """Enhanced passing analysis with system information."""
        # Original passing analysis
        self.analyze_passing_play(row, outcome, zone, possessing_team, game_info, is_long_pass)

        team_name = None
        for abbreviation, mapped_team in getattr(self, '_team_abbreviation_map', {}).items():
            if possessing_team == abbreviation:
                team_name = mapped_team
                break

        if team_name is None:
            if possessing_team in [game_info['home_team'], 'HOME']:
                team_name = game_info['home_team']
            elif possessing_team in [game_info['away_team'], 'AWAY']:
                team_name = game_info['away_team']
            else:
                team_name = possessing_team

        if team_name not in self.passing_stats['team_passes']:
            self.passing_stats['team_passes'][team_name] = {
                'total': 0,
                'successful': 0,
                'long': 0,
                'successful_long': 0
            }

        team_stats = self.passing_stats['team_passes'][team_name]
        team_stats['total'] += 1
        successful = outcome in ["Received Pass", "Pass Received"]
        if successful:
            team_stats['successful'] += 1
        if is_long_pass:
            team_stats['long'] += 1
            if successful:
                team_stats['successful_long'] += 1
        
        # Enhanced system-based analysis
        if off_system not in self.event_analysis['offensive_system_passes']:
            self.event_analysis['offensive_system_passes'][off_system] = {'total': 0, 'successful': 0, 'by_zone': {}}
        
        self.event_analysis['offensive_system_passes'][off_system]['total'] += 1
        
        if outcome in ["Received Pass", "Pass Received"]:
            self.event_analysis['offensive_system_passes'][off_system]['successful'] += 1
        
        # Track by zone
        if zone not in self.event_analysis['offensive_system_passes'][off_system]['by_zone']:
            self.event_analysis['offensive_system_passes'][off_system]['by_zone'][zone] = {'total': 0, 'successful': 0}
        
        self.event_analysis['offensive_system_passes'][off_system]['by_zone'][zone]['total'] += 1
        if outcome in ["Received Pass", "Pass Received"]:
            self.event_analysis['offensive_system_passes'][off_system]['by_zone'][zone]['successful'] += 1
    
    def analyze_shot_by_system(self, event: str, outcome: str, notes: str, off_system: str) -> None:
        """Analyze shots by position and offensive system."""
        # Extract position from notes (assuming format like "TEAM POS Name attempts...")
        position = self.extract_position_from_notes(notes)
        
        if off_system not in self.event_analysis['position_shots_by_system']:
            self.event_analysis['position_shots_by_system'][off_system] = {}
        
        if position not in self.event_analysis['position_shots_by_system'][off_system]:
            self.event_analysis['position_shots_by_system'][off_system][position] = {
                'total_shots': 0, 'goals': 0, 'saves': 0, 'blocked': 0, 'missed': 0
            }
        
        self.event_analysis['position_shots_by_system'][off_system][position]['total_shots'] += 1
        
        # Categorize shot outcome
        outcome_lower = outcome.lower()
        if 'goal' in outcome_lower:
            self.event_analysis['position_shots_by_system'][off_system][position]['goals'] += 1
        elif 'save' in outcome_lower:
            self.event_analysis['position_shots_by_system'][off_system][position]['saves'] += 1
        elif 'block' in outcome_lower:
            self.event_analysis['position_shots_by_system'][off_system][position]['blocked'] += 1
        else:
            self.event_analysis['position_shots_by_system'][off_system][position]['missed'] += 1
    
    def analyze_goal_by_system(self, notes: str, off_system: str) -> None:
        """Analyze goals by offensive system."""
        if off_system not in self.event_analysis['goals_by_offensive_system']:
            self.event_analysis['goals_by_offensive_system'][off_system] = {'total': 0, 'by_position': {}}
        
        self.event_analysis['goals_by_offensive_system'][off_system]['total'] += 1
        
        # Extract position from notes
        position = self.extract_position_from_notes(notes)
        
        if position not in self.event_analysis['goals_by_offensive_system'][off_system]['by_position']:
            self.event_analysis['goals_by_offensive_system'][off_system]['by_position'][position] = 0
        
        self.event_analysis['goals_by_offensive_system'][off_system]['by_position'][position] += 1
    
    def extract_position_from_notes(self, notes: str) -> str:
        """Extract player position from play notes."""
        # Look for patterns like "TEAM POS Name" in notes
        import re
        
        # Handle injury update format first: "Injury Update: TEAM POS FirstName LastName has sustained..."
        injury_pattern = r'Injury Update: ([A-Z]+) ([CDFG]) ([A-Z][a-z]+) ([A-Z][a-z]+) has sustained'
        injury_match = re.search(injury_pattern, notes)
        if injury_match:
            return self.normalize_position(injury_match.group(2))
        
        # Common patterns: "TEAM C Name", "TEAM F Name", "TEAM D Name", "TEAM G Name"
        pos_pattern = r'\b([A-Z]+)\s+([CDFGcdfg])\s+'
        match = re.search(pos_pattern, notes)
        
        if match:
            return self.normalize_position(match.group(2))
        
        # Fallback: look for position words
        if any(word in notes for word in ['Center', 'C ']):
            return 'C'
        elif any(word in notes for word in ['Forward', 'F ', 'LW ', 'RW ']):
            return 'F'
        elif any(word in notes for word in ['Defense', 'Defender', 'D ']):
            return 'D'
        elif any(word in notes for word in ['Goalie', 'Goaltender', 'G ']):
            return 'G'
        
        return 'F'  # Default to forward
    
    def extract_player_name_from_notes(self, notes: str) -> str:
        """Extract player name from play notes."""
        import re
        
        # Handle injury update format: "Injury Update: TEAM POS FirstName LastName has sustained..."
        injury_pattern = r'Injury Update: ([A-Z]+) ([CDFG]) ([A-Z][a-z]+) ([A-Z][a-z]+) has sustained'
        injury_match = re.search(injury_pattern, notes)
        if injury_match:
            first_name, last_name = injury_match.group(3), injury_match.group(4)
            return f"{first_name} {last_name}"
        
        # Try to extract name patterns like "TEAM POS FirstName LastName" or "FirstName LastName"
        # Look for capitalized words that could be names
        name_pattern = r'\b([A-Z][a-z]+)\s+([A-Z][a-z]+)\b'
        matches = re.findall(name_pattern, notes)
        
        if matches:
            # Return the first reasonable name match (skip team abbreviations)
            for first, last in matches:
                if len(first) > 2 and len(last) > 2:  # Skip short abbreviations
                    return f"{first} {last}"
        
        return 'Unknown Player'
    
    def extract_team_from_notes(self, notes: str, game_info: Dict = None) -> str:
        """Extract team name from play notes."""
        import re
        
        # Handle injury update format: "Injury Update: TEAM POS FirstName LastName has sustained..."
        injury_pattern = r'Injury Update: ([A-Z]+) ([CDFG]) ([A-Z][a-z]+) ([A-Z][a-z]+) has sustained'
        injury_match = re.search(injury_pattern, notes)
        if injury_match:
            team_abbreviation = injury_match.group(1)
            # Try to match team abbreviation to full team name
            if game_info:
                home_team = game_info.get('home_team', '')
                away_team = game_info.get('away_team', '')
                # Simple matching - could be improved with a team abbreviation map
                if team_abbreviation in home_team or home_team.startswith(team_abbreviation):
                    return home_team
                elif team_abbreviation in away_team or away_team.startswith(team_abbreviation):
                    return away_team
            return team_abbreviation  # Return abbreviation if we can't match to full name
        
        if not game_info:
            return 'Unknown'
        
        # Check if home or away team is mentioned in notes
        home_team = game_info.get('home_team', '')
        away_team = game_info.get('away_team', '')
        
        if home_team in notes:
            return home_team
        elif away_team in notes:
            return away_team
        
        return 'Unknown'
    
    def track_injury(self, injury_type: str, severity: str, position: str, player_name: str = 'Unknown', team: str = 'Unknown', recovery_days: str = '0', game_info: Dict = None) -> None:
        """Track injury statistics from box score data with detailed records."""
        # Skip recording if injury data is not meaningful
        if not injury_type or injury_type.lower() in ['unknown', '', 'injury', 'none']:
            return
        if severity.lower() in ['unknown', ''] and player_name.lower() in ['unknown', ''] and team.lower() in ['unknown', '']:
            return
            
        self.injury_stats['total_injuries'] += 1
        
        # Track by type
        if injury_type not in self.injury_stats['injuries_by_type']:
            self.injury_stats['injuries_by_type'][injury_type] = 0
        self.injury_stats['injuries_by_type'][injury_type] += 1
        
        # Track by severity
        if severity not in self.injury_stats['injuries_by_severity']:
            self.injury_stats['injuries_by_severity'][severity] = 0
        self.injury_stats['injuries_by_severity'][severity] += 1
        
        # Track by position
        normalized_position = self.normalize_position(position)
        if normalized_position not in self.injury_stats['injuries_by_position']:
            self.injury_stats['injuries_by_position'][normalized_position] = 0
        self.injury_stats['injuries_by_position'][normalized_position] += 1
        
        # Store detailed injury record
        injury_record = {
            'injury_id': len(self.detailed_injury_records) + 1,
            'injury_type': injury_type,
            'severity': severity,
            'position': normalized_position,
            'player_name': player_name,
            'team': team,
            'recovery_days': self.parse_recovery_days(recovery_days),
            'game_number': len(self.games_data) + 1 if game_info else 0,
            'home_team': game_info.get('home_team', 'Unknown') if game_info else 'Unknown',
            'away_team': game_info.get('away_team', 'Unknown') if game_info else 'Unknown',
            'game_score': f"{game_info.get('home_score', 0)}-{game_info.get('away_score', 0)}" if game_info else '0-0',
            'causing_event': 'Box Score Analysis'  # Will be overridden if from play-by-play
        }
        
        self.detailed_injury_records.append(injury_record)
    
    def parse_recovery_days(self, recovery_str: str) -> int:
        """Parse recovery days from various string formats."""
        try:
            if isinstance(recovery_str, (int, float)):
                return int(recovery_str)
            
            recovery_str = str(recovery_str).strip()
            if recovery_str.isdigit():
                return int(recovery_str)
            
            # Try to extract numbers from strings like "5 days" or "2-3 weeks"
            import re
            numbers = re.findall(r'\d+', recovery_str)
            if numbers:
                return int(numbers[0])
            
            return 0
        except:
            return 0
    
    def track_injury_from_pbp(self, row, notes: str, game_info: Dict = None) -> None:
        """Track injury from play-by-play data with detailed records."""
        import re
        
        # Extract player and team info from notes first to validate
        player_name = self.extract_player_name_from_notes(notes)
        team = self.extract_team_from_notes(notes, game_info)
        position = self.extract_position_from_notes(notes)
        
        # Skip if we can't extract meaningful player information
        if player_name.lower() in ['unknown', 'unknown player'] and team.lower() in ['unknown']:
            return
        
        # Extract injury type and severity from injury update format
        # "Injury Update: TEAM POS FirstName LastName has sustained a (Severity) injury (InjuryType) and will be out for..."
        injury_type = "Unknown"
        severity = "Unknown"
        
        # Try to extract from injury update format
        injury_detail_pattern = r'has sustained a ([A-Za-z]+) injury \(([^)]+)\)'
        injury_detail_match = re.search(injury_detail_pattern, notes)
        if injury_detail_match:
            severity = injury_detail_match.group(1)
            injury_type = injury_detail_match.group(2)
        
        # Extract event type that caused injury (if available)
        event_type = "Injury Update"
        if "body check" in notes.lower():
            event_type = "Body Check"
        elif "stick check" in notes.lower():
            event_type = "Stick Check"
        elif "shot" in notes.lower() or "block" in notes.lower():
            event_type = "Shot/Blocked"
        elif "fight" in notes.lower():
            event_type = "Fighting"
        elif "pass" in notes.lower():
            event_type = "Passing Play"
        elif "faceoff" in notes.lower():
            event_type = "Faceoff"
        
        # Track by event type
        if event_type not in self.injury_stats['injuries_by_event']:
            self.injury_stats['injuries_by_event'][event_type] = 0
        self.injury_stats['injuries_by_event'][event_type] += 1
        
        # Increment total injuries for valid play-by-play injuries
        self.injury_stats['total_injuries'] += 1
        
        # Create detailed injury record for play-by-play injuries
        injury_record = {
            'injury_id': len(self.detailed_injury_records) + 1,
            'injury_type': injury_type,
            'severity': severity,
            'position': self.normalize_position(position),
            'player_name': player_name,
            'team': team,
            'recovery_days': 0,  # Not available from play-by-play
            'game_number': len(self.games_data) + 1 if game_info else 0,
            'home_team': game_info.get('home_team', 'Unknown') if game_info else 'Unknown',
            'away_team': game_info.get('away_team', 'Unknown') if game_info else 'Unknown',
            'game_score': f"{game_info.get('home_score', 0)}-{game_info.get('away_score', 0)}" if game_info else '0-0',
            'causing_event': event_type
        }
        
        self.detailed_injury_records.append(injury_record)

    def update_system_wins_losses(self, game_info: Dict) -> None:
        """Update system win/loss statistics."""
        winner = game_info['winner']
        
        # Update offensive system stats
        if winner == 'home':
            self.update_system_stat('offensive_wins', game_info['home_offensive_system'], 1)
            self.update_system_stat('offensive_losses', game_info['away_offensive_system'], 1)
            self.update_system_stat('defensive_wins', game_info['home_defensive_system'], 1)
            self.update_system_stat('defensive_losses', game_info['away_defensive_system'], 1)
        else:
            self.update_system_stat('offensive_wins', game_info['away_offensive_system'], 1)
            self.update_system_stat('offensive_losses', game_info['home_offensive_system'], 1)
            self.update_system_stat('defensive_wins', game_info['away_defensive_system'], 1)
            self.update_system_stat('defensive_losses', game_info['home_defensive_system'], 1)
    
    def update_position_stat(self, stat_type: str, position: str, value: int) -> None:
        """Update position-based statistics."""
        if position not in self.position_stats[stat_type]:
            self.position_stats[stat_type][position] = 0
        self.position_stats[stat_type][position] += value
    
    def update_system_stat(self, stat_type: str, system: str, value: int) -> None:
        """Update system-based statistics."""
        if system not in self.system_stats[stat_type]:
            self.system_stats[stat_type][system] = 0
        self.system_stats[stat_type][system] += value
    
    def normalize_position(self, position: str) -> str:
        """Normalize position strings."""
        pos = str(position).strip().upper()
        if pos in ['C', 'CENTER']:
            return 'C'
        elif pos in ['F', 'FORWARD', 'LW', 'RW', 'L', 'R']:
            return 'F'
        elif pos in ['D', 'DEFENSE', 'DEFENDER']:
            return 'D'
        elif pos in ['G', 'GOALIE', 'GOALTENDER']:
            return 'G'
        else:
            return 'F'  # Default to forward for unknown positions
    
    def parse_time_to_minutes(self, time_str: str) -> float:
        """Parse MM:SS format to minutes."""
        try:
            if ':' in str(time_str):
                parts = str(time_str).split(':')
                return float(parts[0]) + float(parts[1]) / 60
            else:
                return float(time_str) if str(time_str).replace('.', '').isdigit() else 0
        except:
            return 0
    
    def is_long_pass(self, zone: str) -> bool:
        """Determine if a pass is considered 'long'."""
        zone = str(zone).lower()
        # Consider passes from neutral zone or goal areas as long passes
        return 'neutral' in zone or 'goal' in zone
    
    def generate_reports(self) -> None:
        """Generate all analysis reports."""
        print("Generating analysis reports...")
        
        # Generate individual reports
        self.generate_position_stats_report()
        self.generate_system_stats_report()
        self.generate_passing_stats_report()
        self.generate_injury_stats_report()
        self.generate_detailed_injury_report()
        self.generate_summary_report()
        
        # Generate new system-based reports
        self.generate_system_events_report()
        self.generate_system_passing_report()
        self.generate_system_shots_report()
        self.generate_system_goals_report()
        self.generate_system_usage_report()
        
        print(f"Reports saved to: {self.output_path}")
    
    def generate_position_stats_report(self) -> None:
        """Generate position-based statistics report."""
        data = []
        positions = set()
        
        # Collect all positions
        for stat_type in self.position_stats:
            positions.update(self.position_stats[stat_type].keys())
        
        for position in sorted(positions):
            row = {
                'Position': position,
                'Goals': self.position_stats['goals'].get(position, 0),
                'Assists': self.position_stats['assists'].get(position, 0),
                'Shots': self.position_stats['shots'].get(position, 0),
                'Penalty_Minutes': round(self.position_stats['penalty_minutes'].get(position, 0), 2)
            }
            data.append(row)
        
        df = pd.DataFrame(data)
        output_file = self.output_path / 'position_statistics.csv'
        df.to_csv(output_file, index=False)
        print(f"Position statistics saved to: {output_file}")
    
    def generate_system_stats_report(self) -> None:
        """Generate system-based statistics report."""
        data = []
        systems = set()
        
        # Collect all systems
        for stat_type in self.system_stats:
            systems.update(self.system_stats[stat_type].keys())
        
        for system in sorted(systems):
            if system and system != "Unknown":
                wins = self.system_stats['offensive_wins'].get(system, 0)
                losses = self.system_stats['offensive_losses'].get(system, 0)
                win_pct = wins / (wins + losses) if (wins + losses) > 0 else 0
                
                row = {
                    'System': system,
                    'System_Type': 'Offensive',
                    'Wins': wins,
                    'Losses': losses,
                    'Win_Percentage': round(win_pct * 100, 2),
                    'Goals': self.system_stats['offensive_goals'].get(system, 0),
                    'Shots': self.system_stats['offensive_shots'].get(system, 0)
                }
                data.append(row)
        
        # Add defensive systems
        def_systems = set()
        def_systems.update(self.system_stats['defensive_wins'].keys())
        def_systems.update(self.system_stats['defensive_losses'].keys())
        
        for system in sorted(def_systems):
            if system and system != "Unknown":
                wins = self.system_stats['defensive_wins'].get(system, 0)
                losses = self.system_stats['defensive_losses'].get(system, 0)
                win_pct = wins / (wins + losses) if (wins + losses) > 0 else 0
                
                row = {
                    'System': system,
                    'System_Type': 'Defensive',
                    'Wins': wins,
                    'Losses': losses,
                    'Win_Percentage': round(win_pct * 100, 2),
                    'Goals': 0,  # Defensive systems don't directly score
                    'Shots': 0   # Defensive systems don't directly shoot
                }
                data.append(row)
        
        df = pd.DataFrame(data)
        output_file = self.output_path / 'system_statistics.csv'
        df.to_csv(output_file, index=False)
        print(f"System statistics saved to: {output_file}")
    
    def generate_passing_stats_report(self) -> None:
        """Generate passing statistics report."""
        # Overall passing stats
        total_passes = self.passing_stats['total_passes']
        successful_passes = self.passing_stats['successful_passes']
        long_passes = self.passing_stats['long_passes']
        successful_long_passes = self.passing_stats['successful_long_passes']
        
        pass_success_pct = (successful_passes / total_passes * 100) if total_passes > 0 else 0
        long_pass_success_pct = (successful_long_passes / long_passes * 100) if long_passes > 0 else 0
        
        data = [{
            'Metric': 'Overall Passing',
            'Total_Passes': total_passes,
            'Successful_Passes': successful_passes,
            'Success_Percentage': round(pass_success_pct, 2),
            'Long_Passes': long_passes,
            'Successful_Long_Passes': successful_long_passes,
            'Long_Pass_Success_Percentage': round(long_pass_success_pct, 2)
        }]
        
        # System-based passing stats
        for system, stats in self.passing_stats['system_passes'].items():
            if system and system != "Unknown" and stats['total'] > 0:
                success_pct = (stats['successful'] / stats['total'] * 100)
                long_pass_success_pct = (stats['successful_long'] / stats['long'] * 100) if stats['long'] > 0 else 0
                data.append({
                    'Metric': f'Offensive System: {system}',
                    'Total_Passes': stats['total'],
                    'Successful_Passes': stats['successful'],
                    'Success_Percentage': round(success_pct, 2),
                    'Long_Passes': stats['long'],
                    'Successful_Long_Passes': stats['successful_long'],
                    'Long_Pass_Success_Percentage': round(long_pass_success_pct, 2)
                })
        
        # Defensive system pass defense stats
        for system, stats in self.passing_stats['system_defense_passes'].items():
            if system and system != "Unknown" and stats['total_against'] > 0:
                defense_pct = (stats['defended'] / stats['total_against'] * 100)
                data.append({
                    'Metric': f'Defensive System: {system}',
                    'Total_Passes': stats['total_against'],
                    'Successful_Passes': stats['total_against'] - stats['defended'],
                    'Success_Percentage': round(100 - defense_pct, 2),
                    'Long_Passes': 0,
                    'Successful_Long_Passes': 0,
                    'Long_Pass_Success_Percentage': 0
                })
        
        df = pd.DataFrame(data)
        output_file = self.output_path / 'passing_statistics.csv'
        df.to_csv(output_file, index=False)
        print(f"Passing statistics saved to: {output_file}")
    
    def generate_injury_stats_report(self) -> None:
        """Generate injury statistics report."""
        output_file = self.output_path / 'injury_statistics.csv'
        
        total_games = len(self.games_data)
        total_injuries = self.injury_stats['total_injuries']
        
        data = []
        
        # Overall injury statistics
        data.append({
            'Category': 'Overall',
            'Metric': 'Total Games Analyzed',
            'Value': total_games,
            'Count': '',
            'Percentage': ''
        })
        
        data.append({
            'Category': 'Overall',
            'Metric': 'Total Injuries',
            'Value': total_injuries,
            'Count': '',
            'Percentage': ''
        })
        
        if total_games > 0:
            avg_injuries_per_game = total_injuries / total_games
            data.append({
                'Category': 'Overall',
                'Metric': 'Average Injuries Per Game',
                'Value': round(avg_injuries_per_game, 3),
                'Count': '',
                'Percentage': ''
            })
            
            if total_injuries > 0:
                games_per_injury = total_games / total_injuries
                data.append({
                    'Category': 'Overall',
                    'Metric': 'Games Per Injury',
                    'Value': round(games_per_injury, 2),
                    'Count': '',
                    'Percentage': ''
                })
        
        data.append({
            'Category': 'Overall',
            'Metric': 'Games With Injuries',
            'Value': self.injury_stats['games_with_injuries'],
            'Count': '',
            'Percentage': ''
        })
        
        data.append({
            'Category': 'Overall',
            'Metric': 'Games Without Injuries',
            'Value': self.injury_stats['games_without_injuries'],
            'Count': '',
            'Percentage': ''
        })
        
        if total_games > 0:
            injury_game_percentage = (self.injury_stats['games_with_injuries'] / total_games) * 100
            data.append({
                'Category': 'Overall',
                'Metric': 'Percentage of Games With Injuries',
                'Value': round(injury_game_percentage, 1),
                'Count': '',
                'Percentage': f"{round(injury_game_percentage, 1)}%"
            })
        
        # Injury distribution per game
        if self.injury_stats['injuries_per_game']:
            from collections import Counter
            injury_distribution = Counter(self.injury_stats['injuries_per_game'])
            
            for injuries, count in sorted(injury_distribution.items()):
                percentage = (count / total_games) * 100
                data.append({
                    'Category': 'Injuries Per Game Distribution',
                    'Metric': f'{injuries} injuries per game',
                    'Value': count,
                    'Count': f'{count} games',
                    'Percentage': f'{round(percentage, 1)}%'
                })
        
        # Injury types
        if self.injury_stats['injuries_by_type']:
            sorted_types = sorted(self.injury_stats['injuries_by_type'].items(), 
                                key=lambda x: x[1], reverse=True)
            
            for injury_type, count in sorted_types:
                percentage = (count / total_injuries) * 100
                data.append({
                    'Category': 'Injuries By Type',
                    'Metric': injury_type,
                    'Value': count,
                    'Count': count,
                    'Percentage': f'{round(percentage, 1)}%'
                })
        
        # Injury severity
        if self.injury_stats['injuries_by_severity']:
            sorted_severity = sorted(self.injury_stats['injuries_by_severity'].items(), 
                                   key=lambda x: x[1], reverse=True)
            
            for severity, count in sorted_severity:
                percentage = (count / total_injuries) * 100
                data.append({
                    'Category': 'Injuries By Severity',
                    'Metric': severity,
                    'Value': count,
                    'Count': count,
                    'Percentage': f'{round(percentage, 1)}%'
                })
        
        # Injuries by position
        if self.injury_stats['injuries_by_position']:
            sorted_positions = sorted(self.injury_stats['injuries_by_position'].items(), 
                                    key=lambda x: x[1], reverse=True)
            
            for position, count in sorted_positions:
                percentage = (count / total_injuries) * 100
                data.append({
                    'Category': 'Injuries By Position',
                    'Metric': position,
                    'Value': count,
                    'Count': count,
                    'Percentage': f'{round(percentage, 1)}%'
                })
        
        # Injuries by event type
        if self.injury_stats['injuries_by_event']:
            sorted_events = sorted(self.injury_stats['injuries_by_event'].items(), 
                                 key=lambda x: x[1], reverse=True)
            
            for event, count in sorted_events:
                percentage = (count / total_injuries) * 100
                data.append({
                    'Category': 'Injuries By Causing Event',
                    'Metric': event,
                    'Value': count,
                    'Count': count,
                    'Percentage': f'{round(percentage, 1)}%'
                })
        
        df = pd.DataFrame(data)
        df.to_csv(output_file, index=False)
        print(f"Injury statistics report saved to: {output_file}")
    
    def generate_detailed_injury_report(self) -> None:
        """Generate detailed report of all individual injury occurrences."""
        if not self.detailed_injury_records:
            print("No detailed injury records found.")
            return
        
        output_file = self.output_path / 'detailed_injury_records.csv'
        
        # Convert detailed injury records to DataFrame
        df = pd.DataFrame(self.detailed_injury_records)
        
        # Sort by game number and injury ID for better readability
        df = df.sort_values(['game_number', 'injury_id'])
        
        # Save to CSV
        df.to_csv(output_file, index=False)
        
        print(f"Detailed injury records saved to: {output_file}")
        print(f"Total individual injuries tracked: {len(self.detailed_injury_records)}")
        
        # Generate summary statistics from detailed records
        recovery_days = [record['recovery_days'] for record in self.detailed_injury_records if record['recovery_days'] > 0]
        
        if recovery_days:
            avg_recovery = sum(recovery_days) / len(recovery_days)
            max_recovery = max(recovery_days)
            min_recovery = min(recovery_days)
            
            print(f"Recovery days analysis:")
            print(f"  - Average recovery time: {avg_recovery:.1f} days")
            print(f"  - Longest recovery time: {max_recovery} days")
            print(f"  - Shortest recovery time: {min_recovery} days")
            
            # Count injuries by recovery time ranges
            short_term = sum(1 for days in recovery_days if days <= 7)
            medium_term = sum(1 for days in recovery_days if 8 <= days <= 21)
            long_term = sum(1 for days in recovery_days if days > 21)
            
            print(f"  - Short-term injuries (≤7 days): {short_term}")
            print(f"  - Medium-term injuries (8-21 days): {medium_term}")
            print(f"  - Long-term injuries (>21 days): {long_term}")
    
    def generate_summary_report(self) -> None:
        """Generate a summary report of all statistics."""
        summary_data = []
        
        # Add key metrics
        total_games = len(self.games_data)
        total_passes = self.passing_stats['total_passes']
        pass_success_rate = (self.passing_stats['successful_passes'] / total_passes * 100) if total_passes > 0 else 0
        
        summary_data.append(['Total Games Analyzed', total_games])
        summary_data.append(['Total Passes Analyzed', total_passes])
        summary_data.append(['Overall Pass Success Rate (%)', round(pass_success_rate, 2)])
        
        # Top scoring position
        if self.position_stats['goals']:
            top_scoring_pos = max(self.position_stats['goals'], key=self.position_stats['goals'].get)
            summary_data.append(['Top Scoring Position', f"{top_scoring_pos} ({self.position_stats['goals'][top_scoring_pos]} goals)"])
        
        # Most successful offensive system
        if self.system_stats['offensive_wins']:
            top_off_system = max(self.system_stats['offensive_wins'], key=self.system_stats['offensive_wins'].get)
            wins = self.system_stats['offensive_wins'][top_off_system]
            losses = self.system_stats['offensive_losses'].get(top_off_system, 0)
            win_pct = wins / (wins + losses) * 100 if (wins + losses) > 0 else 0
            summary_data.append(['Most Successful Offensive System', f"{top_off_system} ({wins}W-{losses}L, {win_pct:.1f}%)"])
        
        df = pd.DataFrame(summary_data, columns=['Metric', 'Value'])
        output_file = self.output_path / 'summary_report.csv'
        df.to_csv(output_file, index=False)
        print(f"Summary report saved to: {output_file}")
    
    def generate_system_events_report(self) -> None:
        """Generate events analysis by system combinations."""
        data = []
        
        for system_combo, events in self.event_analysis['system_events'].items():
            for event, event_data in events.items():
                total = event_data['total']
                for outcome, count in event_data['outcomes'].items():
                    percentage = (count / total * 100) if total > 0 else 0
                    data.append({
                        'System_Combination': system_combo,
                        'Event': event,
                        'Outcome': outcome,
                        'Count': count,
                        'Total_Event_Count': total,
                        'Percentage': round(percentage, 2)
                    })
        
        if data:
            df = pd.DataFrame(data)
            output_file = self.output_path / 'system_events_analysis.csv'
            df.to_csv(output_file, index=False)
            print(f"System events analysis saved to: {output_file}")
    
    def generate_system_passing_report(self) -> None:
        """Generate passing success by offensive system with normalization."""
        data = []
        
        for system, pass_data in self.event_analysis['offensive_system_passes'].items():
            if system and system != "Unknown":
                total = pass_data['total']
                successful = pass_data['successful']
                success_rate = (successful / total * 100) if total > 0 else 0
                
                # Get normalization data
                games_used = self.system_usage['offensive_system_games'].get(system, 1)
                teams_used = len(self.system_usage['offensive_system_teams'].get(system, set()))
                
                row = {
                    'Offensive_System': system,
                    'Total_Passes': total,
                    'Successful_Passes': successful,
                    'Success_Rate': round(success_rate, 2),
                    'Games_Used': games_used,
                    'Teams_Using_System': teams_used,
                    'Passes_Per_Game': round(total / games_used, 1) if games_used > 0 else 0,
                    'Successful_Passes_Per_Game': round(successful / games_used, 1) if games_used > 0 else 0
                }
                data.append(row)
                
                # Add zone-specific data with normalization
                for zone, zone_data in pass_data['by_zone'].items():
                    zone_total = zone_data['total']
                    zone_successful = zone_data['successful']
                    zone_success_rate = (zone_successful / zone_total * 100) if zone_total > 0 else 0
                    
                    zone_row = {
                        'Offensive_System': f"{system} ({zone})",
                        'Total_Passes': zone_total,
                        'Successful_Passes': zone_successful,
                        'Success_Rate': round(zone_success_rate, 2),
                        'Games_Used': games_used,
                        'Teams_Using_System': teams_used,
                        'Passes_Per_Game': round(zone_total / games_used, 1) if games_used > 0 else 0,
                        'Successful_Passes_Per_Game': round(zone_successful / games_used, 1) if games_used > 0 else 0
                    }
                    data.append(zone_row)
        
        if data:
            df = pd.DataFrame(data)
            output_file = self.output_path / 'system_passing_analysis.csv'
            df.to_csv(output_file, index=False)
            print(f"System passing analysis saved to: {output_file}")
    
    def generate_system_shots_report(self) -> None:
        """Generate shots by position by offensive system with normalization."""
        data = []
        
        for system, position_data in self.event_analysis['position_shots_by_system'].items():
            if system and system != "Unknown":
                # Get normalization data
                games_used = self.system_usage['offensive_system_games'].get(system, 1)
                teams_used = len(self.system_usage['offensive_system_teams'].get(system, set()))
                
                for position, shot_data in position_data.items():
                    total_shots = shot_data['total_shots']
                    goals = shot_data['goals']
                    shooting_pct = (goals / total_shots * 100) if total_shots > 0 else 0
                    
                    row = {
                        'Offensive_System': system,
                        'Position': position,
                        'Total_Shots': total_shots,
                        'Goals': goals,
                        'Saves': shot_data['saves'],
                        'Blocked': shot_data['blocked'],
                        'Missed': shot_data['missed'],
                        'Shooting_Percentage': round(shooting_pct, 2),
                        'Games_Used': games_used,
                        'Teams_Using_System': teams_used,
                        'Shots_Per_Game': round(total_shots / games_used, 2) if games_used > 0 else 0,
                        'Goals_Per_Game': round(goals / games_used, 2) if games_used > 0 else 0
                    }
                    data.append(row)
        
        if data:
            df = pd.DataFrame(data)
            output_file = self.output_path / 'system_shots_by_position.csv'
            df.to_csv(output_file, index=False)
            print(f"System shots by position saved to: {output_file}")
    
    def generate_system_goals_report(self) -> None:
        """Generate goals by offensive system with normalization."""
        data = []
        
        for system, goal_data in self.event_analysis['goals_by_offensive_system'].items():
            if system and system != "Unknown":
                total_goals = goal_data['total']
                
                # Get normalization data
                games_used = self.system_usage['offensive_system_games'].get(system, 1)
                teams_used = len(self.system_usage['offensive_system_teams'].get(system, set()))
                
                # Overall system stats
                row = {
                    'Offensive_System': system,
                    'Position': 'Total',
                    'Goals': total_goals,
                    'Games_Used': games_used,
                    'Teams_Using_System': teams_used,
                    'Goals_Per_Game': round(total_goals / games_used, 2) if games_used > 0 else 0,
                    'Goals_Per_Team_Per_Game': round(total_goals / (games_used * teams_used), 2) if (games_used > 0 and teams_used > 0) else 0
                }
                data.append(row)
                
                # Position breakdown
                for position, goals in goal_data['by_position'].items():
                    row = {
                        'Offensive_System': system,
                        'Position': position,
                        'Goals': goals,
                        'Games_Used': games_used,
                        'Teams_Using_System': teams_used,
                        'Goals_Per_Game': round(goals / games_used, 2) if games_used > 0 else 0,
                        'Goals_Per_Team_Per_Game': round(goals / (games_used * teams_used), 2) if (games_used > 0 and teams_used > 0) else 0
                    }
                    data.append(row)
        
        if data:
            df = pd.DataFrame(data)
            output_file = self.output_path / 'system_goals_analysis.csv'
            df.to_csv(output_file, index=False)
            print(f"System goals analysis saved to: {output_file}")
    
    def generate_system_usage_report(self) -> None:
        """Generate system usage frequency report for normalization context."""
        data = []
        
        # Offensive systems usage
        total_offensive_games = sum(self.system_usage['offensive_system_games'].values())
        for system, games in self.system_usage['offensive_system_games'].items():
            if system != 'Unknown':
                teams = len(self.system_usage['offensive_system_teams'].get(system, set()))
                usage_percentage = (games / total_offensive_games * 100) if total_offensive_games > 0 else 0
                
                row = {
                    'System_Type': 'Offensive',
                    'System_Name': system,
                    'Games_Used': games,
                    'Teams_Using': teams,
                    'Usage_Percentage': round(usage_percentage, 2),
                    'Avg_Games_Per_Team': round(games / teams, 1) if teams > 0 else 0
                }
                data.append(row)
        
        # Defensive systems usage
        total_defensive_games = sum(self.system_usage['defensive_system_games'].values())
        for system, games in self.system_usage['defensive_system_games'].items():
            if system != 'Unknown':
                teams = len(self.system_usage['defensive_system_teams'].get(system, set()))
                usage_percentage = (games / total_defensive_games * 100) if total_defensive_games > 0 else 0
                
                row = {
                    'System_Type': 'Defensive',
                    'System_Name': system,
                    'Games_Used': games,
                    'Teams_Using': teams,
                    'Usage_Percentage': round(usage_percentage, 2),
                    'Avg_Games_Per_Team': round(games / teams, 1) if teams > 0 else 0
                }
                data.append(row)
        
        if data:
            df = pd.DataFrame(data)
            output_file = self.output_path / 'system_usage_frequency.csv'
            df.to_csv(output_file, index=False)
            print(f"System usage frequency saved to: {output_file}")


def main():
    """Main function to run the analysis."""
    if len(sys.argv) > 1:
        # Use command line argument for folder name
        folder_name = sys.argv[1]
    else:
        # Default to test_run_15
        folder_name = "test_run_15"
    
    # Set up paths
    current_dir = Path(__file__).parent
    test_results_path = current_dir.parent / "test_results"
    output_path = current_dir / "output"
    
    # Initialize analyzer
    analyzer = HockeyAnalyzer(str(test_results_path), str(output_path))
    
    # Analyze specified folder
    folder_path = test_results_path / folder_name
    if folder_path.exists():
        analyzer.analyze_folder(str(folder_path))
        analyzer.generate_reports()
        print(f"\nAnalysis complete! Check the output folder for results.")
        print(f"Analyzed {len(analyzer.games_data)} games from {folder_name}")
    else:
        print(f"Error: Folder {folder_path} does not exist")
        print(f"Available folders in {test_results_path}:")
        for item in test_results_path.iterdir():
            if item.is_dir():
                print(f"  - {item.name}")


if __name__ == "__main__":
    main()
