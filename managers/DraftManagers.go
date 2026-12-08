package managers

import (
	"context"
	"fmt"
	"log"
	"math/rand"
	"sort"
	"strconv"
	"sync"
	"time"

	util "github.com/CalebRose/SimHockey/_util"
	"github.com/CalebRose/SimHockey/dbprovider"
	fb "github.com/CalebRose/SimHockey/firebase"
	"github.com/CalebRose/SimHockey/repository"
	"github.com/CalebRose/SimHockey/structs"
)

func ImportDraftPicksForSeason(seasonID, season uint) {
	db := dbprovider.GetInstance().GetDB()

	proTeams := GetAllProfessionalTeams()

	rand.Shuffle(len(proTeams), func(i, j int) {
		proTeams[i], proTeams[j] = proTeams[j], proTeams[i]
	})

	rounds := 7
	picksToUpload := []structs.DraftPick{}

	for i := 1; i <= rounds; i++ {
		for idx, team := range proTeams {
			pick := structs.DraftPick{
				SeasonID:    seasonID,
				Season:      season,
				DrafteeID:   0,
				DraftRound:  uint(i),
				DraftNumber: uint(idx) + 1,
				TeamID:      team.ID,
				Team:        team.Abbreviation,
				DraftValue:  float64(rounds) - (float64(i) - 1),
			}

			picksToUpload = append(picksToUpload, pick)
		}
	}

	repository.CreateDraftPickRecordsBatch(db, picksToUpload, 50)
}

func GetAllDraftPicksBySeasonID(id string) []structs.DraftPick {
	return repository.FindDraftPicks(id)
}

func GetDraftBootstrap() structs.ProDraftPageResponse {
	ts := GetTimestamp()
	seasonID := strconv.Itoa(int(ts.SeasonID))
	var wg sync.WaitGroup
	wg.Add(5)
	var (
		draftees         []structs.DraftablePlayer
		collegePlayers   []structs.CollegePlayer
		warRooms         []structs.ProWarRoom
		draftPicks       []structs.DraftPick
		scoutingProfiles []structs.ScoutingProfile
	)

	// Initialize map after variable declaration to ensure proper allocation
	draftPickFormat := make(map[uint][]structs.DraftPick)

	// GetProWarRoomByTeamID
	go func() {
		defer wg.Done()
		warRooms = repository.FindProWarRooms()
	}()

	// GetProDrafteesForDraftPage
	go func() {
		defer wg.Done()
		draftees = repository.FindAllDraftablePlayers(repository.PlayerQuery{})
	}()

	go func() {
		defer wg.Done()
		collegePlayers = repository.FindAllCollegePlayers(repository.PlayerQuery{})
	}()

	// GetAllProWarRooms
	go func() {
		defer wg.Done()
		scoutingProfiles = repository.FindScoutingProfiles(repository.ScoutProfileQuery{FilterOutRemovedProfiles: true})
	}()

	// GetAllCurrentSeasonDraftPicksForDraftRoom
	go func() {
		defer wg.Done()
		draftPicks = repository.FindDraftPicks(seasonID)
	}()

	// Wait for all goroutines to complete
	wg.Wait()

	warRoomMap := MakeProWarRoomMapByTeamID(warRooms)
	collegeDraftablePlayers := MakeDraftablePlayerList(collegePlayers)
	cleanedDraftablePlayers := MakeDraftablePlayerListWithGrades(draftees)

	finalDraftablePlayerList := append(cleanedDraftablePlayers, collegeDraftablePlayers...)

	sort.Slice(finalDraftablePlayerList, func(i, j int) bool {
		// Sort by overall desc and then age desc
		if finalDraftablePlayerList[i].Overall == finalDraftablePlayerList[j].Overall {
			return finalDraftablePlayerList[i].Age > finalDraftablePlayerList[j].Age
		}
		return finalDraftablePlayerList[i].Overall > finalDraftablePlayerList[j].Overall
	})

	for _, pick := range draftPicks {
		roundIdx := uint(pick.DraftRound)
		if roundIdx > 0 {
			// Ensure the map is not nil before assignment
			if draftPickFormat == nil {
				draftPickFormat = make(map[uint][]structs.DraftPick)
			}
			draftPickFormat[roundIdx] = append(draftPickFormat[roundIdx], pick)
		} else {
			log.Panicln("Invalid round to insert pick!")
		}
	}

	res := structs.ProDraftPageResponse{
		WarRoomMap:       warRoomMap,
		DraftablePlayers: finalDraftablePlayerList,
		DraftPicks:       draftPickFormat,
		ScoutingProfiles: scoutingProfiles,
	}

	return res
}

func CreateScoutingProfile(dto structs.ScoutingProfileDTO) structs.ScoutingProfile {
	db := dbprovider.GetInstance().GetDB()

	scoutProfile := repository.FindScoutingProfile(repository.ScoutProfileQuery{PlayerID: strconv.Itoa(int(dto.PlayerID)), TeamID: strconv.Itoa(int(dto.TeamID))})

	// If Recruit Already Exists
	if scoutProfile.PlayerID > 0 && scoutProfile.TeamID > 0 {
		scoutProfile.ReplaceOnBoard()
		repository.SaveScoutingProfileRecord(scoutProfile, db)
		return scoutProfile
	}

	newScoutingProfile := structs.ScoutingProfile{
		PlayerID:         dto.PlayerID,
		TeamID:           dto.TeamID,
		ShowCount:        0,
		RemovedFromBoard: false,
	}

	repository.CreateScoutingProfileRecord(newScoutingProfile, db)

	return newScoutingProfile
}

func RemovePlayerFromScoutBoard(id string) {
	db := dbprovider.GetInstance().GetDB()

	scoutProfile := repository.FindScoutingProfile(repository.ScoutProfileQuery{ID: id})

	scoutProfile.RemoveFromBoard()

	repository.SaveScoutingProfileRecord(scoutProfile, db)
}

func GetScoutingDataByPlayerID(id string) structs.ScoutingDataResponse {
	ts := GetTimestamp()
	lastSeasonID := ts.SeasonID - 1
	lastSeasonIDSTR := strconv.Itoa(int(lastSeasonID))

	collegePlayerRecord := repository.FindCollegePlayer(repository.PlayerQuery{ID: id})

	seasonStats := repository.FindCollegePlayerSeasonStatRecord(id, lastSeasonIDSTR, "2")
	teamID := strconv.Itoa(int(collegePlayerRecord.TeamID))
	collegeStandings := repository.FindAllCollegeStandings(repository.StandingsQuery{SeasonID: lastSeasonIDSTR, TeamID: teamID})
	standing := structs.CollegeStandings{}
	if len(collegeStandings) > 0 {
		standing = collegeStandings[0]
	}

	return structs.ScoutingDataResponse{
		DrafteeSeasonStats: seasonStats,
		TeamStandings:      standing,
	}
}

func RevealScoutingAttribute(dto structs.RevealAttributeDTO) bool {
	db := dbprovider.GetInstance().GetDB()

	scoutProfile := repository.FindScoutingProfile(repository.ScoutProfileQuery{ID: strconv.Itoa(int(dto.ScoutProfileID))})

	if scoutProfile.ID == 0 {
		return false
	}

	scoutProfile.RevealAttribute(dto.Attribute)

	warRoom := repository.FindProWarRoomRecord(repository.ScoutProfileQuery{TeamID: strconv.Itoa(int(dto.TeamID))})

	if warRoom.ID == 0 || warRoom.SpentPoints >= warRoom.ScoutingPoints || warRoom.SpentPoints+dto.Points > warRoom.ScoutingPoints {
		return false
	}

	warRoom.AddToSpentPoints(dto.Points)
	repository.SaveScoutingProfileRecord(scoutProfile, db)
	repository.SaveProWarRoomRecord(warRoom, db)
	return true
}

func ExportDraftedPlayers(picks []structs.DraftPick) bool {
	db := dbprovider.GetInstance().GetDB()
	ts := GetTimestamp()

	newProPlayerRecords := []structs.ProfessionalPlayer{}
	newContractRecords := []structs.ProContract{}
	var prevCollegeStandings []structs.CollegeStandings
	if ts.SeasonID <= 1 {
		log.Printf("achievement: no preceding college season for draft season %d", ts.SeasonID)
	} else if err := db.Where("season_id = ? AND league_id = ?", ts.SeasonID-1, 1).Find(&prevCollegeStandings).Error; err != nil {
		log.Printf("achievement: load college standings for draft season %d: %v", ts.SeasonID, err)
	}
	collegeStandingsMap := MakeCollegeStandingsMap(prevCollegeStandings)
	collegePlayers := repository.FindAllCollegePlayers(repository.PlayerQuery{})
	draftableCollegePlayerMap := MakeCollegePlayerMap(collegePlayers)
	proPlayers := repository.FindAllProPlayers(repository.PlayerQuery{})
	proPlayerMap := MakeProfessionalPlayerMap(proPlayers)
	draftPicks := repository.FindDraftPicks(strconv.Itoa(int(ts.SeasonID)))
	draftPickMap := MakeDraftPickMapByPickID(draftPicks)
	var achievements []PendingAchievement
	collectAchievement := func(pick structs.DraftPick, collegePlayer structs.CollegePlayer, draftee structs.DraftablePlayer) {
		if pick.SeasonID != ts.SeasonID {
			return
		}
		awards, err := draftDevelopmentAchievements(pick, collegePlayer, draftee, collegeStandingsMap)
		if err != nil {
			log.Printf("achievement: draft pick %d: %v", pick.ID, err)
		} else {
			achievements = append(achievements, awards...)
		}
	}

	for _, pick := range picks {
		if pick.IsVoid {
			continue
		}
		playerId := strconv.Itoa(int(pick.DrafteeID))
		draftee := repository.FindDraftablePlayerRecord(repository.ScoutProfileQuery{PlayerID: playerId})
		collegePlayer := draftableCollegePlayerMap[pick.DrafteeID]
		isCalledUp := false
		if draftee.DraftablePlayerType == 0 {
			// Update college player record
			collegePlayer.AssignDraftedTeamData(pick)
			repository.SaveCollegeHockeyPlayerRecord(collegePlayer, db)
		} else if draftee.DraftablePlayerType == 1 {
			isCalledUp = true
			draftee.AssignDraftedTeam(pick.DraftNumber, pick.ID, pick.TeamID, pick.Team)
			proPlayer := structs.ProfessionalPlayer{
				Model:          draftee.Model,
				BasePlayer:     draftee.BasePlayer, // Assuming BasePlayer fields are common
				BasePotentials: draftee.BasePotentials,
				DraftedTeamID:  uint8(pick.TeamID),
				DraftedTeam:    pick.Team,
				DraftedRound:   uint8(pick.DraftRound),
				DraftedPick:    uint16(pick.DraftNumber),
				DraftedYearID:  pick.SeasonID,
				DraftPickID:    pick.ID,
				CollegeID:      draftee.CollegeID,
				Year:           1,
			}
			proPlayer.AssignDraftedTeam(pick.TeamID, pick.Team, 1)
			proPlayer.FinancialPreference = uint8(util.GenerateNormalizedIntFromRange(1, 9))
			proPlayer.MarketPreference = uint8(util.GenerateNormalizedIntFromRange(1, 9))
			playerReference := proPlayerMap[proPlayer.ID]
			if playerReference.ID > 0 {
				existingPick := draftPickMap[pick.ID]
				if existingPick.DrafteeID == pick.DrafteeID {
					collectAchievement(existingPick, collegePlayer, draftee)
				}
				continue
			}
			// year1Salary := util.GetDrafteeSalary(pick.DraftNumber, 1, pick.DraftRound, true)
			// year2Salary := util.GetDrafteeSalary(pick.DraftNumber, 2, pick.DraftRound, true)
			// year3Salary := util.GetDrafteeSalary(pick.DraftNumber, 3, pick.DraftRound, true)
			// year4Salary := util.GetDrafteeSalary(pick.DraftNumber, 4, pick.DraftRound, true)
			year1Salary := float32(1.0)
			year2Salary := float32(1.0)
			year3Salary := float32(1.0)
			year4Salary := float32(1.0)
			yearsRemaining := 4
			contract := structs.ProContract{
				PlayerID:       proPlayer.ID,
				TeamID:         uint(proPlayer.TeamID),
				OriginalTeamID: uint(proPlayer.TeamID),
				ContractLength: yearsRemaining,
				ContractType:   "Rookie",
				Y1BaseSalary:   year1Salary,
				Y2BaseSalary:   year2Salary,
				Y3BaseSalary:   year3Salary,
				Y4BaseSalary:   year4Salary,
				IsActive:       true,
			}
			newContractRecords = append(newContractRecords, contract)
			newProPlayerRecords = append(newProPlayerRecords, proPlayer)
			repository.SaveDraftablePlayerRecord(draftee, db)
		}

		// Fetch Draft pick
		draftPick := draftPickMap[pick.ID]
		draftPick.MapDraftPickResults(pick.DrafteeID)
		draftPick.IsCalledUp = isCalledUp
		repository.SaveDraftPickRecord(draftPick, db)
		collectAchievement(draftPick, collegePlayer, draftee)
	}

	draftablePlayers := repository.FindAllDraftablePlayers(repository.PlayerQuery{})
	// Move all undrafted players as UDFAs

	for _, draftee := range draftablePlayers {
		if draftee.DraftPickID > 0 {
			continue
		}

		proPlayer := structs.ProfessionalPlayer{
			Model:          draftee.Model,
			BasePlayer:     draftee.BasePlayer, // Assuming BasePlayer fields are common
			BasePotentials: draftee.BasePotentials,
			CollegeID:      draftee.CollegeID,
			Year:           1,
			IsUDFA:         true,
			IsFreeAgent:    true,
		}
		proPlayer.Team = ""
		proPlayer.TeamID = 0
		proPlayer.FinancialPreference = uint8(util.GenerateNormalizedIntFromRange(1, 9))
		proPlayer.MarketPreference = uint8(util.GenerateNormalizedIntFromRange(1, 9))
		playerReference := proPlayerMap[proPlayer.ID]
		if playerReference.ID > 0 {
			continue
		}
		newProPlayerRecords = append(newProPlayerRecords, proPlayer)
	}

	if err := repository.CreateProHockeyPlayerRecordsBatch(db, newProPlayerRecords, 250); err != nil {
		log.Printf("draft: create professional players: %v", err)
		return false
	}
	if err := repository.CreateProContractRecordsBatch(db, newContractRecords, 250); err != nil {
		log.Printf("draft: create professional contracts: %v", err)
		return false
	}

	ts.DraftIsOver()
	ts.DraftComplete = true
	repository.SaveTimestamp(ts, db)
	if len(achievements) > 0 {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := AwardPendingAchievements(ctx, achievements, make(map[string]string)); err != nil {
			log.Printf("achievement: draft season %d: %v", ts.SeasonID, err)
		}
	}
	return true
}

func draftDevelopmentAchievements(pick structs.DraftPick, collegePlayer structs.CollegePlayer,
	draftee structs.DraftablePlayer, standings map[uint]structs.CollegeStandings) ([]PendingAchievement, error) {
	if pick.IsVoid || pick.DraftRound != 1 || pick.DrafteeID == 0 {
		return nil, nil
	}
	var teamID uint
	if collegePlayer.ID == pick.DrafteeID && collegePlayer.LeagueID == 1 {
		teamID = uint(collegePlayer.TeamID)
	} else if draftee.ID == pick.DrafteeID && draftee.DraftablePlayerType == 1 {
		teamID = draftee.CollegeID
	}
	standing, found := standings[teamID]
	if teamID == 0 || !found || standing.TeamID != teamID || standing.LeagueID != 1 {
		return nil, nil
	}
	username := humanAchievementUsername(standing.Coach)
	if username == "" {
		return nil, nil
	}
	if standing.SeasonID == 0 || standing.Season == 0 {
		return nil, fmt.Errorf("college team %d has incomplete season data", teamID)
	}
	return []PendingAchievement{{username: username, award: fb.AchievementAward{
		AchievementTypeID: 36, TeamID: int64(teamID), SeasonID: int64(standing.SeasonID),
		Replacements: map[string]string{"Season": strconv.FormatUint(uint64(standing.Season), 10)},
	}}}, nil
}

func BringUpCollegePlayerToPros(pickID string) bool {
	db := dbprovider.GetInstance().GetDB()
	ts := GetTimestamp()
	if !ts.IsOffSeason {
		return false
	}
	draftPick := repository.FindDraftPickRecord(pickID)
	if draftPick.ID == 0 || draftPick.DrafteeID == 0 || draftPick.SeasonID >= ts.SeasonID {
		return false
	}

	collegePlayer := repository.FindCollegePlayer(repository.PlayerQuery{ID: strconv.Itoa(int(draftPick.DrafteeID))})

	if collegePlayer.ID == 0 {
		return false
	}
	if collegePlayer.LeagueID == 1 && collegePlayer.Age < 18 {
		return false
	}
	if collegePlayer.LeagueID == 2 && collegePlayer.Age < 18 {
		return false
	}

	collegeID := collegePlayer.TeamID
	if collegeID == 0 && collegePlayer.PreviousTeamID > 0 {
		collegeID = uint16(collegePlayer.PreviousTeamID)
	}

	proPlayer := structs.ProfessionalPlayer{
		Model:          collegePlayer.Model,
		BasePlayer:     collegePlayer.BasePlayer, // Assuming BasePlayer fields are common
		BasePotentials: collegePlayer.BasePotentials,
		DraftedTeamID:  uint8(draftPick.TeamID),
		DraftedTeam:    draftPick.Team,
		DraftedRound:   uint8(draftPick.DraftRound),
		DraftedPick:    uint16(draftPick.DraftNumber),
		DraftedYearID:  draftPick.SeasonID,
		CollegeID:      uint(collegeID),
		Year:           1,
	}
	proPlayer.AssignDraftedTeam(draftPick.TeamID, draftPick.Team, 1)

	year1Salary := float32(1.0)
	year2Salary := float32(1.0)
	year3Salary := float32(1.0)
	year4Salary := float32(1.0)
	yearsRemaining := 4
	contract := structs.ProContract{
		PlayerID:       proPlayer.ID,
		TeamID:         uint(proPlayer.TeamID),
		OriginalTeamID: uint(proPlayer.TeamID),
		ContractLength: yearsRemaining,
		ContractType:   "Rookie",
		Y1BaseSalary:   year1Salary,
		Y2BaseSalary:   year2Salary,
		Y3BaseSalary:   year3Salary,
		Y4BaseSalary:   year4Salary,
		IsActive:       true,
	}

	repository.CreateProHockeyPlayerRecordsBatch(db, []structs.ProfessionalPlayer{proPlayer}, 1)
	repository.CreateProContractRecordsBatch(db, []structs.ProContract{contract}, 1)

	// Create Historic College Player Record
	historicRecord := structs.HistoricCollegePlayer{
		CollegePlayer: collegePlayer,
	}
	repository.CreateHistoricCollegePlayerRecordsBatch(db, []structs.HistoricCollegePlayer{historicRecord}, 1)

	// Delete Transfer Portal Profile Records if they exist
	db.Where("college_player_id = ?", collegePlayer.ID).Delete(&structs.TransferPortalProfile{})

	// Delete College Player Record
	repository.DeleteCollegeHockeyPlayerRecord(db, collegePlayer)

	// Toggle Draft Pick as called up
	draftPick.IsCalledUp = true
	repository.SaveDraftPickRecord(draftPick, db)
	return true
}
