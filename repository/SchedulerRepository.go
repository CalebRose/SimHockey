package repository

import (
	"github.com/CalebRose/SimHockey/dbprovider"
	"github.com/CalebRose/SimHockey/structs"
	"gorm.io/gorm"
)

type SchedulerQuery struct {
	ID       string
	TeamID   string
	SeasonID string
	WeekID   string
}

func FindCHLGameRequestRecord(q SchedulerQuery) structs.CHLGameRequest {
	db := dbprovider.GetInstance().GetDB()
	var request structs.CHLGameRequest
	query := db.Model(&structs.CHLGameRequest{})
	if q.ID != "" {
		query = query.Where("id = ?", q.ID)
	}
	query.First(&request)
	return request
}

func FindCHLGameRequestRecords(q SchedulerQuery) []structs.CHLGameRequest {
	db := dbprovider.GetInstance().GetDB()
	var requests []structs.CHLGameRequest
	query := db.Model(&structs.CHLGameRequest{})
	if q.TeamID != "" {
		query = query.Where("home_team_id = ? OR away_team_id = ?", q.TeamID, q.TeamID)
	}
	if q.SeasonID != "" {
		query = query.Where("season_id = ?", q.SeasonID)
	}
	if q.WeekID != "" {
		query = query.Where("week_id = ?", q.WeekID)
	}
	query.Find(&requests)
	return requests
}

func CreateCHLGameRequest(request structs.CHLGameRequest, db *gorm.DB) {
	db.Create(&request)
}

func SaveCHLGameRequest(request structs.CHLGameRequest, db *gorm.DB) {
	db.Save(&request)
}

func DeleteCHLGameRequest(request structs.CHLGameRequest, db *gorm.DB) {
	db.Delete(&request)
}

func FindInvitationalRecords(q SchedulerQuery) []structs.HockeyInvitational {
	db := dbprovider.GetInstance().GetDB()
	var requests []structs.HockeyInvitational
	query := db.Model(&structs.HockeyInvitational{})
	query.Find(&requests)
	return requests
}

func FindInvitationalRequestRecords(q SchedulerQuery) []structs.HockeyInvitationalRequest {
	db := dbprovider.GetInstance().GetDB()
	var requests []structs.HockeyInvitationalRequest
	query := db.Model(&structs.HockeyInvitationalRequest{})
	if q.TeamID != "" {
		query = query.Where("team_id = ?", q.TeamID)
	}
	if q.SeasonID != "" {
		query = query.Where("season_id = ?", q.SeasonID)
	}
	if q.WeekID != "" {
		query = query.Where("week_id = ?", q.WeekID)
	}
	query.Find(&requests)
	return requests
}

func CreateInvitationalRequest(request structs.HockeyInvitationalRequest, db *gorm.DB) {
	db.Create(&request)
}

func SaveInvitationalRequest(request structs.HockeyInvitationalRequest, db *gorm.DB) {
	db.Save(&request)
}

func DeleteInvitationalRequest(request structs.HockeyInvitationalRequest, db *gorm.DB) {
	db.Delete(&request)
}

func CreateInvitationalRecordsBatch(db *gorm.DB, requests []structs.HockeyInvitationalRequest, batchSize int) error {
	total := len(requests)
	for i := 0; i < total; i += batchSize {
		end := min(i+batchSize, total)

		if err := db.CreateInBatches(requests[i:end], batchSize).Error; err != nil {
			return err
		}
	}
	return nil
}
