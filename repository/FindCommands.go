package repository

import (
	"log"

	"github.com/CalebRose/SimHockey/dbprovider"
	"github.com/CalebRose/SimHockey/structs"
)

func FindTimestamp() structs.Timestamp {
	db := dbprovider.GetInstance().GetDB()

	var timestamp structs.Timestamp

	err := db.First(&timestamp).Error
	if err != nil {
		log.Printf("Error querying for timestamp: %v", err)
	}

	return timestamp
}

func FindAllCollegeLineups() []structs.CollegeLineup {
	db := dbprovider.GetInstance().GetDB()

	var lineups []structs.CollegeLineup
	err := db.Find(&lineups).Error
	if err != nil {
		log.Printf("Error querying for college teams: %v", err)

	}

	return lineups
}

func FindCollegeLineupsByTeamID(TeamID string) []structs.CollegeLineup {
	db := dbprovider.GetInstance().GetDB()

	var lineups []structs.CollegeLineup
	err := db.Where("team_id = ?", TeamID).Find(&lineups).Error
	if err != nil {
		log.Printf("Error querying for college teams: %v", err)
	}

	return lineups
}

func FindAllCollegeShootoutLineups() []structs.CollegeShootoutLineup {
	db := dbprovider.GetInstance().GetDB()

	var lineups []structs.CollegeShootoutLineup
	err := db.Find(&lineups).Error
	if err != nil {
		log.Printf("Error querying for college lineups: %v", err)
	}

	return lineups
}

func FindCollegeShootoutLineupByTeamID(TeamID string) structs.CollegeShootoutLineup {
	db := dbprovider.GetInstance().GetDB()

	var lineups structs.CollegeShootoutLineup
	err := db.Where("team_id = ?", TeamID).Find(&lineups).Error
	if err != nil {
		log.Printf("Error querying for college shootout lineups: %v", err)
	}

	return lineups
}

func FindAllProLineups() []structs.ProfessionalLineup {
	db := dbprovider.GetInstance().GetDB()

	var lineups []structs.ProfessionalLineup
	err := db.Find(&lineups).Error
	if err != nil {
		log.Printf("Error querying for college teams: %v", err)

	}

	return lineups
}

func FindProLineupsByTeamID(TeamID string) []structs.ProfessionalLineup {
	db := dbprovider.GetInstance().GetDB()

	var lineups []structs.ProfessionalLineup
	err := db.Where("team_id = ?", TeamID).Find(&lineups).Error
	if err != nil {
		log.Printf("Error querying for college teams: %v", err)
	}

	return lineups
}

func FindAllProShootoutLineups() []structs.ProfessionalShootoutLineup {
	db := dbprovider.GetInstance().GetDB()

	var lineups []structs.ProfessionalShootoutLineup
	err := db.Find(&lineups).Error
	if err != nil {
		log.Printf("Error querying for college lineups: %v", err)
	}

	return lineups
}

func FindProShootoutLineupByTeamID(TeamID string) structs.ProfessionalShootoutLineup {
	db := dbprovider.GetInstance().GetDB()

	var lineups structs.ProfessionalShootoutLineup
	err := db.Where("team_id = ?", TeamID).Find(&lineups).Error
	if err != nil {
		log.Printf("Error querying for college shootout lineups: %v", err)
	}

	return lineups
}

func FindCapsheetRecords() []structs.ProCapsheet {
	db := dbprovider.GetInstance().GetDB()

	capsheets := []structs.ProCapsheet{}

	err := db.Find(&capsheets).Error
	if err != nil {
		log.Fatal(err)
	}
	return capsheets
}
