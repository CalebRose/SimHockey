# Hockey Game Data Analysis Tools

This repository contains Python scripts for analyzing hockey game data from CSV exports. The tools generate comprehensive statistics on player positions, team systems, and gameplay patterns.

## Overview

The analysis tools process two types of CSV files:

- **Box Score Files** (`*_box_score.csv`): Contains player statistics, team scores, and system information
- **Play-by-Play Files** (`*_play_by_play.csv`): Contains detailed game events and passing data

## Generated Statistics

### Position-Based Analysis

- Goals made by player position (C, D, F, G)
- Shots attempted by player position
- Assists by player position
- Penalty minutes by position

### Team System Analysis

- Team wins/losses by offensive system
- Team wins/losses by defensive system
- Goals made by offensive system
- Shots made by offensive system

### Passing Analysis

- Overall passing success percentage
- Long pass success percentage
- Pass success by offensive system
- Pass defense effectiveness by defensive system

## Files

### Main Analysis Scripts

1. **`analyze_data.py`** - Single folder analysis

   - Analyzes a specific test results folder
   - Generates individual reports for that folder
   - Usage: `python analyze_data.py [folder_name]`
   - Default folder: `test_run_15`

2. **`multi_folder_analysis.py`** - Multi-folder comparative analysis
   - Analyzes all test folders and creates comparative reports
   - Generates trend analysis across multiple test runs
   - Usage: `python multi_folder_analysis.py all`
   - Analyze a numeric range: `python multi_folder_analysis.py 80-102`
   - Analyze one folder: `python multi_folder_analysis.py test_run_102`

### Output Files

The scripts generate CSV reports in the `output/` folder:

#### Single Folder Analysis

- `position_statistics.csv` - Goals, assists, shots, and penalty minutes by position
- `system_statistics.csv` - Win/loss records and performance by team systems
- `passing_statistics.csv` - Passing success rates overall and by system
- `summary_report.csv` - Key metrics and top performers

#### Multi-Folder Analysis (Additional)

- `comparative_position_statistics.csv` - Position performance across all test runs
- `comparative_passing_statistics.csv` - Passing performance across all test runs
- `comparative_summary_statistics.csv` - Overall game statistics comparison
- `position_performance_trends.csv` - Statistical trends and averages by position
- `team_standings.csv` - Aggregate team wins, losses, ties, goals, and goal differential
- `team_passing_analysis.csv` - Team pass success, long-pass success, and win percentage
- `team_shot_bonus_analysis.csv` - Per-team shot-bonus distributions, passing context, and shot outcomes

## Usage Examples

### Analyze a Single Test Folder

```bash
# Analyze test_run_15 folder (default)
python analyze_data.py

# Analyze a specific folder
python analyze_data.py test_run_3
```

### Analyze All Test Folders

```bash
# Generate comparative analysis across all test folders
python multi_folder_analysis.py all

# Generate comparative analysis for test runs 80 through 102
python multi_folder_analysis.py 80-102
```

## Requirements

- Python 3.6+
- pandas library
- CSV files in the correct format (from SimHockey game engine)

## Installation

1. Ensure Python 3.6+ is installed
2. Install pandas: `pip install pandas`
3. Place CSV files in appropriate `test_results/test_run_X/` folders
4. Run the analysis scripts

## Data Format Requirements

### Box Score CSV Format

```
Team,1,2,3,OT,T,Offensive System,Defensive System
HomeTeam,1,0,0,0,1,SystemType,SystemType
AwayTeam,0,0,0,0,0,SystemType,SystemType

Home Team
Position,Name,G,A,P,+/-,PIM,TOI,PPG,S,BLK,BCHK,STCHK,FO,Archetype
[player data rows]

Away Team
Position,Name,G,A,P,+/-,PIM,TOI,PPG,S,BLK,BCHK,STCHK,FO,Archetype
[player data rows]
```

New test box scores append `Archetype` to skater and goalie rows. Older test
results do not contain this field.

### Play-by-Play CSV Format

```
Period,TimeOnClock,Time Consumed,Zone,Event,Outcome,Penalty Called,Severity,Fight?,HTS,ATS,PossessingTeam,Notes
[event data rows]
```

## Key Metrics Explained

- **Position Codes**: C (Center), D (Defense), F (Forward), G (Goalie)
- **Pass Success Rate**: Percentage of passes that were successfully received
- **Long Pass**: Passes across zones or from defensive areas
- **System Win Rate**: Percentage of games won using specific offensive/defensive systems
- **Goals per Game**: Average goals scored per game by position/system
- **Shots per Game**: Average shots attempted per game by position/system

## Troubleshooting

### Common Issues

1. **"Error tokenizing data"** - CSV file format mismatch

   - Ensure CSV files match expected format
   - Check for extra commas or malformed rows

2. **"Folder does not exist"** - Invalid folder name

   - Check that the test results folder exists
   - Use exact folder name (case-sensitive)

3. **Empty statistics files** - No valid data processed
   - Verify CSV files contain proper game data
   - Check that team systems are not all "Unknown"

### Debug Information

The scripts provide detailed console output including:

- Number of files found and processed
- Error messages for problematic files
- Summary of games analyzed
- File paths for generated reports

## Future Enhancements

Possible extensions to the analysis:

- Time-based analysis (goals by period)
- Player-specific performance tracking
- Team matchup analysis
- Advanced system effectiveness metrics
- Visualization charts and graphs
- Export to different formats (Excel, JSON)

## Support

For issues or questions:

1. Check the console output for error messages
2. Verify input file formats match expectations
3. Ensure all required dependencies are installed
4. Check file permissions for output directory
