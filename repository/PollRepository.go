package repository

import (
	"log"
	"strconv"

	"github.com/CalebRose/SimHockey/dbprovider"
	"github.com/CalebRose/SimHockey/structs"
	"gorm.io/gorm"
)

func CreateCollegePollRecord(db *gorm.DB, poll structs.CollegePollOfficial) error {
	if err := db.Create(&poll).Error; err != nil {
		return err
	}

	return nil
}

func CreateCollegePollSubmissionRecord(db *gorm.DB, poll structs.CollegePollSubmission) error {
	if err := db.Create(&poll).Error; err != nil {
		return err
	}

	return nil
}

func SaveCollegePollSubmissionRecord(pollRecord structs.CollegePollSubmission, db *gorm.DB) {
	err := db.Save(&pollRecord).Error
	if err != nil {
		log.Panicln("Could not save college player " + strconv.Itoa(int(pollRecord.ID)))
	}
}

func FindAllCollegePolls(weekID, seasonID, username string) []structs.CollegePollSubmission {
	db := dbprovider.GetInstance().GetDB()
	submissions := []structs.CollegePollSubmission{}

	query := db.Model(&submissions)

	// Add conditional filtering based on provided parameters
	if len(weekID) > 0 && len(seasonID) > 0 {
		query = query.Where("week_id = ? AND season_id = ?", weekID, seasonID)
	}
	if len(username) > 0 {
		query = query.Where("username = ?", username)
	}

	// Execute the query and handle errors
	if err := query.Find(&submissions).Error; err != nil {
		return []structs.CollegePollSubmission{}
	}

	return submissions
}

func FindCollegePollSubmission(id, weekID, seasonID, username string) structs.CollegePollSubmission {
	db := dbprovider.GetInstance().GetDB()

	submission := structs.CollegePollSubmission{}
	// Add conditional filtering based on provided parameters
	query := db.Model(&submission)
	if len(weekID) > 0 && len(seasonID) > 0 {
		query = query.Where("week_id = ? AND season_id = ?", weekID, seasonID)
	}
	if len(username) > 0 {
		query = query.Where("username = ?", username)
	}
	if len(id) > 0 {
		query = query.Where("id = ?", id)
	}

	if err := query.Find(&submission).Error; err != nil {
		return structs.CollegePollSubmission{}
	}

	return submission
}

type PollClauses struct {
	WeekID           string
	SeasonID         string
	Username         string
	LessThanSeasonID string
}

func FindCollegePollOfficial(clauses PollClauses) []structs.CollegePollOfficial {
	db := dbprovider.GetInstance().GetDB()
	officialPoll := []structs.CollegePollOfficial{}
	query := db.Model(&officialPoll)
	if len(clauses.SeasonID) > 0 {
		query = query.Where("season_id = ?", clauses.SeasonID)
	}
	if len(clauses.WeekID) > 0 {
		query = query.Where("week_id = ?", clauses.WeekID)
	}
	if len(clauses.Username) > 0 {
		query = query.Where("username = ?", clauses.Username)
	}
	if len(clauses.LessThanSeasonID) > 0 {
		query = query.Where("season_id < ?", clauses.LessThanSeasonID)
	}

	if err := query.Find(&officialPoll).Error; err != nil {
		return []structs.CollegePollOfficial{}
	}

	return officialPoll
}
