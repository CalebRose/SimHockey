#!/usr/bin/env python3
"""
Hockey Game Data Multi-Folder Analyzer

This script analyzes hockey game data from multiple test result folders
and generates comprehensive comparative statistics.
"""

import pandas as pd
import os
import re
from pathlib import Path
import sys

# Add current directory to Python path to import analyze_data
current_dir = Path(__file__).parent
sys.path.insert(0, str(current_dir))

from analyze_data import HockeyAnalyzer

def analyze_all_folders(test_results_path: str, output_path: str):
    """Analyze all test folders and create comparative reports."""
    
    test_path = Path(test_results_path)
    output_path = Path(output_path)
    output_path.mkdir(exist_ok=True)
    
    # Get all test folders
    test_folders = [f for f in test_path.iterdir() if f.is_dir() and f.name.startswith('test_run')]
    test_folders.sort(key=natural_test_folder_key)
    
    print(f"Found {len(test_folders)} test folders to analyze")
    
    # Store results from each folder
    all_results = {}
    
    for folder in test_folders:
        print(f"\nAnalyzing {folder.name}...")
        
        # Create analyzer for this folder
        analyzer = HockeyAnalyzer(str(test_path), str(output_path))
        
        # Analyze this specific folder
        analyzer.analyze_folder(str(folder))
        
        # Store results
        all_results[folder.name] = {
            'analyzer': analyzer,
            'games_count': len(analyzer.games_data),
            'position_stats': analyzer.position_stats,
            'system_stats': analyzer.system_stats,
            'passing_stats': analyzer.passing_stats,
            'injury_stats': analyzer.injury_stats,
            'team_shot_stats': analyzer.team_shot_stats
        }
        
        print(f"Processed {len(analyzer.games_data)} games")
    
    # Generate comparative reports
    generate_comparative_reports(all_results, output_path)
    
    return all_results

def natural_test_folder_key(folder: Path):
    """Sort test_run folders numerically instead of lexicographically."""
    match = re.search(r'(\d+)$', folder.name)
    return (int(match.group(1)) if match else 0, folder.name)

def analyze_selected_folders(test_results_path: str, output_path: str, test_folders: list):
    """Analyze a selected set of test folders and create comparative reports."""
    test_path = Path(test_results_path)
    output_path = Path(output_path)
    output_path.mkdir(exist_ok=True)

    all_results = {}
    for folder in sorted(test_folders, key=natural_test_folder_key):
        print(f"\nAnalyzing {folder.name}...")
        analyzer = HockeyAnalyzer(str(test_path), str(output_path))
        analyzer.analyze_folder(str(folder))
        all_results[folder.name] = {
            'analyzer': analyzer,
            'games_count': len(analyzer.games_data),
            'position_stats': analyzer.position_stats,
            'system_stats': analyzer.system_stats,
            'passing_stats': analyzer.passing_stats,
            'injury_stats': analyzer.injury_stats,
            'team_shot_stats': analyzer.team_shot_stats
        }
        print(f"Processed {len(analyzer.games_data)} games")

    generate_comparative_reports(all_results, output_path)
    return all_results

def generate_comparative_reports(all_results: dict, output_path: Path):
    """Generate comparative reports across all test folders."""
    
    print("\nGenerating comparative reports...")
    
    # 1. Position stats comparison
    position_comparison = []
    for folder_name, results in all_results.items():
        pos_stats = results['position_stats']
        games_count = results['games_count']
        
        for position in ['C', 'D', 'F', 'G']:
            row = {
                'Folder': folder_name,
                'Games': games_count,
                'Position': position,
                'Goals': pos_stats['goals'].get(position, 0),
                'Assists': pos_stats['assists'].get(position, 0),
                'Shots': pos_stats['shots'].get(position, 0),
                'Penalty_Minutes': round(pos_stats['penalty_minutes'].get(position, 0), 2),
                'Goals_Per_Game': round(pos_stats['goals'].get(position, 0) / games_count, 2) if games_count > 0 else 0,
                'Shots_Per_Game': round(pos_stats['shots'].get(position, 0) / games_count, 2) if games_count > 0 else 0
            }
            position_comparison.append(row)
    
    df_positions = pd.DataFrame(position_comparison)
    position_file = output_path / 'comparative_position_statistics.csv'
    df_positions.to_csv(position_file, index=False)
    print(f"Comparative position statistics saved to: {position_file}")
    
    # 2. Passing stats comparison
    passing_comparison = []
    for folder_name, results in all_results.items():
        pass_stats = results['passing_stats']
        games_count = results['games_count']
        
        total_passes = pass_stats['total_passes']
        successful_passes = pass_stats['successful_passes']
        long_passes = pass_stats['long_passes']
        successful_long_passes = pass_stats['successful_long_passes']
        
        row = {
            'Folder': folder_name,
            'Games': games_count,
            'Total_Passes': total_passes,
            'Successful_Passes': successful_passes,
            'Pass_Success_Rate': round((successful_passes / total_passes * 100), 2) if total_passes > 0 else 0,
            'Long_Passes': long_passes,
            'Successful_Long_Passes': successful_long_passes,
            'Long_Pass_Success_Rate': round((successful_long_passes / long_passes * 100), 2) if long_passes > 0 else 0,
            'Passes_Per_Game': round(total_passes / games_count, 1) if games_count > 0 else 0,
            'Successful_Passes_Per_Game': round(successful_passes / games_count, 1) if games_count > 0 else 0
        }
        passing_comparison.append(row)
    
    df_passing = pd.DataFrame(passing_comparison)
    passing_file = output_path / 'comparative_passing_statistics.csv'
    df_passing.to_csv(passing_file, index=False)
    print(f"Comparative passing statistics saved to: {passing_file}")
    
    # 3. Injury stats comparison
    injury_comparison = []
    for folder_name, results in all_results.items():
        injury_stats = results['injury_stats']
        games_count = results['games_count']
        
        total_injuries = injury_stats['total_injuries']
        games_with_injuries = injury_stats['games_with_injuries']
        
        row = {
            'Folder': folder_name,
            'Games': games_count,
            'Total_Injuries': total_injuries,
            'Games_With_Injuries': games_with_injuries,
            'Games_Without_Injuries': injury_stats['games_without_injuries'],
            'Injuries_Per_Game': round(total_injuries / games_count, 3) if games_count > 0 else 0,
            'Games_Per_Injury': round(games_count / total_injuries, 2) if total_injuries > 0 else float('inf'),
            'Percentage_Games_With_Injuries': round((games_with_injuries / games_count * 100), 1) if games_count > 0 else 0,
            'Most_Common_Injury_Type': max(injury_stats['injuries_by_type'], key=injury_stats['injuries_by_type'].get) if injury_stats['injuries_by_type'] else 'None',
            'Most_Common_Severity': max(injury_stats['injuries_by_severity'], key=injury_stats['injuries_by_severity'].get) if injury_stats['injuries_by_severity'] else 'None'
        }
        injury_comparison.append(row)
    
    df_injury = pd.DataFrame(injury_comparison)
    injury_file = output_path / 'comparative_injury_statistics.csv'
    df_injury.to_csv(injury_file, index=False)
    print(f"Comparative injury statistics saved to: {injury_file}")
    
    # 4. Overall summary comparison
    summary_comparison = []
    for folder_name, results in all_results.items():
        games_count = results['games_count']
        pos_stats = results['position_stats']
        pass_stats = results['passing_stats']
        injury_stats = results['injury_stats']
        
        total_goals = sum(pos_stats['goals'].values())
        total_shots = sum(pos_stats['shots'].values())
        total_assists = sum(pos_stats['assists'].values())
        total_pim = sum(pos_stats['penalty_minutes'].values())
        total_injuries = injury_stats['total_injuries']
        
        row = {
            'Folder': folder_name,
            'Games': games_count,
            'Total_Goals': total_goals,
            'Total_Shots': total_shots,
            'Total_Assists': total_assists,
            'Total_Penalty_Minutes': round(total_pim, 2),
            'Total_Injuries': total_injuries,
            'Goals_Per_Game': round(total_goals / games_count, 2) if games_count > 0 else 0,
            'Shots_Per_Game': round(total_shots / games_count, 1) if games_count > 0 else 0,
            'Injuries_Per_Game': round(total_injuries / games_count, 3) if games_count > 0 else 0,
            'Shooting_Percentage': round((total_goals / total_shots * 100), 2) if total_shots > 0 else 0,
            'Pass_Success_Rate': round((pass_stats['successful_passes'] / pass_stats['total_passes'] * 100), 2) if pass_stats['total_passes'] > 0 else 0
        }
        summary_comparison.append(row)
    
    df_summary = pd.DataFrame(summary_comparison)
    summary_file = output_path / 'comparative_summary_statistics.csv'
    df_summary.to_csv(summary_file, index=False)
    print(f"Comparative summary statistics saved to: {summary_file}")
    
    # 5. Position performance trends
    generate_position_trends(df_positions, output_path)

    # 5. Team standings
    generate_team_standings(all_results, output_path)

    # 6. Team passing performance
    generate_team_passing_analysis(all_results, output_path)

    # 7. Team shot bonus distributions
    generate_team_shot_bonus_analysis(all_results, output_path)
    
    # 8. Detailed injury analysis
    generate_comparative_injury_analysis(all_results, output_path)
    
    print(f"\nAll comparative reports generated in: {output_path}")

def generate_team_standings(all_results: dict, output_path: Path):
    """Generate aggregate team standings across the selected test runs."""
    team_records = {}

    for folder_results in all_results.values():
        analyzer = folder_results['analyzer']
        for game in analyzer.games_data:
            home_team = game.get('home_team', 'Unknown')
            away_team = game.get('away_team', 'Unknown')
            home_score = game.get('home_score', 0)
            away_score = game.get('away_score', 0)

            for team_name in (home_team, away_team):
                if team_name not in team_records:
                    team_records[team_name] = {
                        'Team': team_name,
                        'Games': 0,
                        'Wins': 0,
                        'Losses': 0,
                        'Ties': 0,
                        'Goals_For': 0,
                        'Goals_Against': 0
                    }

            home_record = team_records[home_team]
            away_record = team_records[away_team]
            home_record['Games'] += 1
            away_record['Games'] += 1
            home_record['Goals_For'] += home_score
            home_record['Goals_Against'] += away_score
            away_record['Goals_For'] += away_score
            away_record['Goals_Against'] += home_score

            if home_score > away_score:
                home_record['Wins'] += 1
                away_record['Losses'] += 1
            elif away_score > home_score:
                away_record['Wins'] += 1
                home_record['Losses'] += 1
            else:
                home_record['Ties'] += 1
                away_record['Ties'] += 1

    standings = []
    for record in team_records.values():
        games = record['Games']
        record['Win_Percentage'] = round((record['Wins'] / games * 100), 2) if games else 0
        record['Points'] = (record['Wins'] * 2) + record['Ties']
        record['Goal_Differential'] = record['Goals_For'] - record['Goals_Against']
        standings.append(record)

    df_standings = pd.DataFrame(standings)
    if not df_standings.empty:
        df_standings = df_standings.sort_values(
            ['Win_Percentage', 'Goal_Differential', 'Wins', 'Goals_For', 'Team'],
            ascending=[False, False, False, False, True]
        )
        standings_file = output_path / 'team_standings.csv'
        df_standings.to_csv(standings_file, index=False)
        print(f"Team standings saved to: {standings_file}")

def generate_team_passing_analysis(all_results: dict, output_path: Path):
    """Generate aggregate pass performance and its relationship to team wins."""
    team_passing = {}
    team_records = {}

    for folder_results in all_results.values():
        analyzer = folder_results['analyzer']

        for team_name, stats in analyzer.passing_stats['team_passes'].items():
            if team_name not in team_passing:
                team_passing[team_name] = {
                    'Team': team_name,
                    'Total_Passes': 0,
                    'Successful_Passes': 0,
                    'Long_Passes': 0,
                    'Successful_Long_Passes': 0
                }
            team_passing[team_name]['Total_Passes'] += stats['total']
            team_passing[team_name]['Successful_Passes'] += stats['successful']
            team_passing[team_name]['Long_Passes'] += stats['long']
            team_passing[team_name]['Successful_Long_Passes'] += stats['successful_long']

        for game in analyzer.games_data:
            home_team = game.get('home_team', 'Unknown')
            away_team = game.get('away_team', 'Unknown')
            home_score = game.get('home_score', 0)
            away_score = game.get('away_score', 0)

            for team_name in (home_team, away_team):
                if team_name not in team_records:
                    team_records[team_name] = {'Games': 0, 'Wins': 0, 'Ties': 0}
            team_records[home_team]['Games'] += 1
            team_records[away_team]['Games'] += 1

            if home_score > away_score:
                team_records[home_team]['Wins'] += 1
            elif away_score > home_score:
                team_records[away_team]['Wins'] += 1
            else:
                team_records[home_team]['Ties'] += 1
                team_records[away_team]['Ties'] += 1

    rows = []
    for team_name, stats in team_passing.items():
        total = stats['Total_Passes']
        successful = stats['Successful_Passes']
        long_total = stats['Long_Passes']
        long_successful = stats['Successful_Long_Passes']
        record = team_records.get(team_name, {'Games': 0, 'Wins': 0, 'Ties': 0})
        games = record['Games']

        rows.append({
            'Team': team_name,
            'Games': games,
            'Wins': record['Wins'],
            'Ties': record['Ties'],
            'Win_Percentage': round(record['Wins'] / games * 100, 2) if games else 0,
            'Total_Passes': total,
            'Successful_Passes': successful,
            'Pass_Success_Percentage': round(successful / total * 100, 2) if total else 0,
            'Long_Passes': long_total,
            'Successful_Long_Passes': long_successful,
            'Long_Pass_Success_Percentage': round(long_successful / long_total * 100, 2) if long_total else 0,
            'Passes_Per_Game': round(total / games, 1) if games else 0
        })

    df_passing = pd.DataFrame(rows)
    if not df_passing.empty:
        df_passing = df_passing.sort_values(
            ['Pass_Success_Percentage', 'Win_Percentage', 'Total_Passes', 'Team'],
            ascending=[False, False, False, True]
        )
        passing_file = output_path / 'team_passing_analysis.csv'
        df_passing.to_csv(passing_file, index=False)
        print(f"Team passing analysis saved to: {passing_file}")

def generate_team_shot_bonus_analysis(all_results: dict, output_path: Path):
    """Generate per-team shot-bonus and consecutive-pass distributions."""
    team_shots = {}

    for folder_results in all_results.values():
        analyzer = folder_results['analyzer']
        for team_name, stats in analyzer.team_shot_stats.items():
            if team_name not in team_shots:
                team_shots[team_name] = {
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

            aggregate = team_shots[team_name]
            for key in ('total_shots', 'goals', 'saved', 'missed', 'blocked',
                        'assisted_goals', 'unassisted_goals'):
                aggregate[key] += stats[key]
            aggregate['shot_bonuses'].extend(stats['shot_bonuses'])
            aggregate['momentum'].extend(stats['momentum'])
            aggregate['consecutive_passes'].extend(stats['consecutive_passes'])
            for bin_name, count in stats['bonus_bins'].items():
                aggregate['bonus_bins'][bin_name] += count
            for bin_name, count in stats['pass_bins'].items():
                aggregate['pass_bins'][bin_name] += count

    rows = []
    for team_name, stats in team_shots.items():
        total_shots = stats['total_shots']
        shot_bonuses = pd.Series(stats['shot_bonuses'], dtype='float64')
        momentum = pd.Series(stats['momentum'], dtype='float64')
        consecutive_passes = pd.Series(stats['consecutive_passes'], dtype='int64')
        row = {
            'Team': team_name,
            'Team_ID_Fallback': team_name.startswith('Team ID '),
            'Total_Shots': total_shots,
            'Goals': stats['goals'],
            'Saved': stats['saved'],
            'Missed': stats['missed'],
            'Blocked': stats['blocked'],
            'Goal_Percentage': round(stats['goals'] / total_shots * 100, 2) if total_shots else 0,
            'Assisted_Goals': stats['assisted_goals'],
            'Unassisted_Goals': stats['unassisted_goals'],
            'Mean_Shot_Bonus': round(shot_bonuses.mean(), 3) if not shot_bonuses.empty else 0,
            'Median_Shot_Bonus': round(shot_bonuses.median(), 3) if not shot_bonuses.empty else 0,
            'Std_Shot_Bonus': round(shot_bonuses.std(), 3) if len(shot_bonuses) > 1 else 0,
            'Mean_Momentum': round(momentum.mean(), 3) if not momentum.empty else 0,
            'Mean_Consecutive_Passes': round(consecutive_passes.mean(), 3) if not consecutive_passes.empty else 0
        }
        row.update({f"Bonus_{name.replace('-', '_').replace('>', 'Over_')}": count
                    for name, count in stats['bonus_bins'].items()})
        row.update({f"Passes_{name}": count
                    for name, count in stats['pass_bins'].items()})
        rows.append(row)

    df_shots = pd.DataFrame(rows)
    if not df_shots.empty:
        df_shots = df_shots.sort_values(
            ['Goal_Percentage', 'Mean_Shot_Bonus', 'Total_Shots', 'Team'],
            ascending=[False, False, False, True]
        )
        shot_file = output_path / 'team_shot_bonus_analysis.csv'
        df_shots.to_csv(shot_file, index=False)
        print(f"Team shot bonus analysis saved to: {shot_file}")

def generate_position_trends(df_positions: pd.DataFrame, output_path: Path):
    """Generate position performance trend analysis."""
    
    # Calculate averages and trends by position
    position_trends = df_positions.groupby('Position').agg({
        'Goals_Per_Game': ['mean', 'std', 'min', 'max'],
        'Shots_Per_Game': ['mean', 'std', 'min', 'max'],
        'Goals': ['sum', 'mean'],
        'Shots': ['sum', 'mean'],
        'Assists': ['sum', 'mean'],
        'Penalty_Minutes': ['sum', 'mean']
    }).round(3)
    
    # Flatten column names
    position_trends.columns = ['_'.join(col).strip() for col in position_trends.columns]
    position_trends = position_trends.reset_index()
    
    trends_file = output_path / 'position_performance_trends.csv'
    position_trends.to_csv(trends_file, index=False)
    print(f"Position performance trends saved to: {trends_file}")

def generate_comparative_injury_analysis(all_results: dict, output_path: Path):
    """Generate comprehensive injury analysis across all test folders."""
    
    print("\nGenerating comprehensive injury analysis...")
    
    # 1. Combined detailed injury records
    all_detailed_injuries = []
    for folder_name, results in all_results.items():
        for injury_record in results['analyzer'].detailed_injury_records:
            # Add folder identifier to each record
            enhanced_record = injury_record.copy()
            enhanced_record['test_folder'] = folder_name
            enhanced_record['folder_game_number'] = enhanced_record['game_number']  # Original game number within folder
            enhanced_record['global_injury_id'] = len(all_detailed_injuries) + 1  # New global ID
            all_detailed_injuries.append(enhanced_record)
    
    if all_detailed_injuries:
        df_detailed_injuries = pd.DataFrame(all_detailed_injuries)
        detailed_file = output_path / 'comparative_detailed_injury_records.csv'
        df_detailed_injuries.to_csv(detailed_file, index=False)
        print(f"Combined detailed injury records saved to: {detailed_file}")
        print(f"Total injuries across all folders: {len(all_detailed_injuries)}")
    
    # 2. Injury type comparison across folders
    injury_type_comparison = []
    all_injury_types = set()
    
    # First, collect all unique injury types
    for folder_name, results in all_results.items():
        all_injury_types.update(results['injury_stats']['injuries_by_type'].keys())
    
    # Generate comparison for each injury type
    for injury_type in sorted(all_injury_types):
        for folder_name, results in all_results.items():
            games_count = results['games_count']
            injury_count = results['injury_stats']['injuries_by_type'].get(injury_type, 0)
            total_injuries = results['injury_stats']['total_injuries']
            
            row = {
                'Folder': folder_name,
                'Injury_Type': injury_type,
                'Count': injury_count,
                'Games': games_count,
                'Rate_Per_Game': round(injury_count / games_count, 4) if games_count > 0 else 0,
                'Percentage_Of_Total_Injuries': round((injury_count / total_injuries * 100), 2) if total_injuries > 0 else 0,
                'Total_Injuries_This_Folder': total_injuries
            }
            injury_type_comparison.append(row)
    
    df_injury_types = pd.DataFrame(injury_type_comparison)
    injury_types_file = output_path / 'comparative_injury_types.csv'
    df_injury_types.to_csv(injury_types_file, index=False)
    print(f"Injury type comparison saved to: {injury_types_file}")
    
    # 3. Injury severity comparison
    injury_severity_comparison = []
    all_severities = set()
    
    # Collect all unique severities
    for folder_name, results in all_results.items():
        all_severities.update(results['injury_stats']['injuries_by_severity'].keys())
    
    for severity in sorted(all_severities):
        for folder_name, results in all_results.items():
            games_count = results['games_count']
            severity_count = results['injury_stats']['injuries_by_severity'].get(severity, 0)
            total_injuries = results['injury_stats']['total_injuries']
            
            row = {
                'Folder': folder_name,
                'Severity': severity,
                'Count': severity_count,
                'Games': games_count,
                'Rate_Per_Game': round(severity_count / games_count, 4) if games_count > 0 else 0,
                'Percentage_Of_Total_Injuries': round((severity_count / total_injuries * 100), 2) if total_injuries > 0 else 0
            }
            injury_severity_comparison.append(row)
    
    df_injury_severity = pd.DataFrame(injury_severity_comparison)
    severity_file = output_path / 'comparative_injury_severity.csv'
    df_injury_severity.to_csv(severity_file, index=False)
    print(f"Injury severity comparison saved to: {severity_file}")
    
    # 4. Injury by position comparison
    injury_position_comparison = []
    all_positions = set(['C', 'D', 'F', 'G'])  # Standard positions
    
    # Also include any additional positions found
    for folder_name, results in all_results.items():
        all_positions.update(results['injury_stats']['injuries_by_position'].keys())
    
    for position in sorted(all_positions):
        for folder_name, results in all_results.items():
            games_count = results['games_count']
            position_injury_count = results['injury_stats']['injuries_by_position'].get(position, 0)
            total_injuries = results['injury_stats']['total_injuries']
            
            row = {
                'Folder': folder_name,
                'Position': position,
                'Injury_Count': position_injury_count,
                'Games': games_count,
                'Injuries_Per_Game': round(position_injury_count / games_count, 4) if games_count > 0 else 0,
                'Percentage_Of_Total_Injuries': round((position_injury_count / total_injuries * 100), 2) if total_injuries > 0 else 0
            }
            injury_position_comparison.append(row)
    
    df_injury_position = pd.DataFrame(injury_position_comparison)
    position_injury_file = output_path / 'comparative_injury_by_position.csv'
    df_injury_position.to_csv(position_injury_file, index=False)
    print(f"Injury by position comparison saved to: {position_injury_file}")
    
    # 5. Recovery time analysis (from detailed records)
    if all_detailed_injuries:
        recovery_analysis = []
        
        # Group by test folder and calculate recovery statistics
        df_injuries = pd.DataFrame(all_detailed_injuries)
        
        for folder_name in df_injuries['test_folder'].unique():
            folder_injuries = df_injuries[df_injuries['test_folder'] == folder_name]
            recovery_days = folder_injuries[folder_injuries['recovery_days'] > 0]['recovery_days']
            
            if len(recovery_days) > 0:
                row = {
                    'Folder': folder_name,
                    'Total_Injuries_With_Recovery_Data': len(recovery_days),
                    'Average_Recovery_Days': round(recovery_days.mean(), 2),
                    'Min_Recovery_Days': recovery_days.min(),
                    'Max_Recovery_Days': recovery_days.max(),
                    'Median_Recovery_Days': round(recovery_days.median(), 2),
                    'Short_Term_Injuries': len(recovery_days[recovery_days <= 7]),
                    'Medium_Term_Injuries': len(recovery_days[(recovery_days > 7) & (recovery_days <= 21)]),
                    'Long_Term_Injuries': len(recovery_days[recovery_days > 21])
                }
            else:
                row = {
                    'Folder': folder_name,
                    'Total_Injuries_With_Recovery_Data': 0,
                    'Average_Recovery_Days': 0,
                    'Min_Recovery_Days': 0,
                    'Max_Recovery_Days': 0,
                    'Median_Recovery_Days': 0,
                    'Short_Term_Injuries': 0,
                    'Medium_Term_Injuries': 0,
                    'Long_Term_Injuries': 0
                }
            
            recovery_analysis.append(row)
        
        df_recovery = pd.DataFrame(recovery_analysis)
        recovery_file = output_path / 'comparative_injury_recovery_analysis.csv'
        df_recovery.to_csv(recovery_file, index=False)
        print(f"Recovery time analysis saved to: {recovery_file}")
    
    # 6. Overall injury trends summary
    generate_injury_trends_summary(all_results, output_path)

def generate_injury_trends_summary(all_results: dict, output_path: Path):
    """Generate a summary of injury trends across all folders."""
    
    injury_trends = []
    
    for folder_name, results in all_results.items():
        injury_stats = results['injury_stats']
        games_count = results['games_count']
        
        # Calculate key metrics
        total_injuries = injury_stats['total_injuries']
        games_with_injuries = injury_stats['games_with_injuries']
        injuries_per_game = total_injuries / games_count if games_count > 0 else 0
        injury_rate_percentage = (games_with_injuries / games_count * 100) if games_count > 0 else 0
        
        # Most common injury type and severity
        most_common_type = max(injury_stats['injuries_by_type'], key=injury_stats['injuries_by_type'].get) if injury_stats['injuries_by_type'] else 'None'
        most_common_severity = max(injury_stats['injuries_by_severity'], key=injury_stats['injuries_by_severity'].get) if injury_stats['injuries_by_severity'] else 'None'
        most_injured_position = max(injury_stats['injuries_by_position'], key=injury_stats['injuries_by_position'].get) if injury_stats['injuries_by_position'] else 'None'
        
        # Injury distribution
        injury_types_count = len(injury_stats['injuries_by_type'])
        injury_severities_count = len(injury_stats['injuries_by_severity'])
        
        row = {
            'Folder': folder_name,
            'Total_Games': games_count,
            'Total_Injuries': total_injuries,
            'Games_With_Injuries': games_with_injuries,
            'Injuries_Per_Game': round(injuries_per_game, 4),
            'Injury_Rate_Percentage': round(injury_rate_percentage, 2),
            'Unique_Injury_Types': injury_types_count,
            'Unique_Severities': injury_severities_count,
            'Most_Common_Injury_Type': most_common_type,
            'Most_Common_Severity': most_common_severity,
            'Most_Injured_Position': most_injured_position,
            'Games_Without_Injuries': injury_stats['games_without_injuries']
        }
        injury_trends.append(row)
    
    df_trends = pd.DataFrame(injury_trends)
    trends_file = output_path / 'injury_trends_summary.csv'
    df_trends.to_csv(trends_file, index=False)
    print(f"Injury trends summary saved to: {trends_file}")
    
    # Calculate overall statistics across all folders
    total_games_all = df_trends['Total_Games'].sum()
    total_injuries_all = df_trends['Total_Injuries'].sum()
    total_games_with_injuries = df_trends['Games_With_Injuries'].sum()
    
    print(f"\n=== OVERALL INJURY STATISTICS ACROSS ALL FOLDERS ===")
    print(f"Total games analyzed: {total_games_all}")
    print(f"Total injuries recorded: {total_injuries_all}")
    print(f"Average injuries per game: {total_injuries_all/total_games_all:.4f}" if total_games_all > 0 else "No games analyzed")
    print(f"Games with injuries: {total_games_with_injuries} ({total_games_with_injuries/total_games_all*100:.1f}%)" if total_games_all > 0 else "No games analyzed")
    print(f"Games without injuries: {total_games_all - total_games_with_injuries}")

def main():
    """Main function to run multi-folder analysis."""

    current_dir = Path(__file__).parent
    test_results_path = current_dir.parent / "test_results"
    output_path = current_dir / "output"
    available_folders = sorted(
        [f for f in test_results_path.iterdir() if f.is_dir() and f.name.startswith('test_run')],
        key=natural_test_folder_key
    )

    if len(sys.argv) > 1:
        argument = sys.argv[1]
        if argument == "all":
            selected_folders = available_folders
        elif re.fullmatch(r'\d+\-\d+', argument):
            start_text, end_text = argument.split('-', 1)
            start, end = int(start_text), int(end_text)
            if start > end:
                start, end = end, start
            selected_folders = [
                f for f in available_folders
                if re.search(r'(\d+)$', f.name) and start <= int(re.search(r'(\d+)$', f.name).group(1)) <= end
            ]
        else:
            selected_folders = [
                f for f in available_folders
                if f.name == argument or f.name == f"test_run_{argument}"
            ]
    else:
        selected_folders = available_folders

    if not selected_folders:
        print("No matching test folders found.")
        print("Usage:")
        print("  python multi_folder_analysis.py all")
        print("  python multi_folder_analysis.py 80-102")
        print("  python multi_folder_analysis.py test_run_102")
        return

    results = analyze_selected_folders(str(test_results_path), str(output_path), selected_folders)

    print(f"\nMulti-folder analysis complete!")
    print(f"Analyzed {len(results)} test folders")
    total_games = sum(r['games_count'] for r in results.values())
    print(f"Total games analyzed: {total_games}")

if __name__ == "__main__":
    main()