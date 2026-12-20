package main

import (
	"fmt"
	"log"
	"time"

	"github.com/Embeded-playground/Goparkir/internal/config"
	"github.com/Embeded-playground/Goparkir/internal/database"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("[FATAL] Configuration load failed: %v", err)
	}

	db, err := connectDB(cfg.DBDSN, 5)
	if err != nil {
		log.Fatalf("[FATAL] Database connection failed: %v", err)
	}

	if err := database.SeedAll(db); err != nil {
		log.Fatalf("[FATAL] Database migration+seed failed: %v", err)
	}

	log.Println("[INFO] Standalone migration+seed completed successfully.")
}

func connectDB(dsn string, retries int) (*gorm.DB, error) {
	var db *gorm.DB
	var err error
	for i := 1; i <= retries; i++ {
		db, err = gorm.Open(postgres.Open(dsn), &gorm.Config{})
		if err == nil {
			sqlDB, err := db.DB()
			if err == nil {
				sqlDB.SetMaxOpenConns(10)
				sqlDB.SetMaxIdleConns(5)
				sqlDB.SetConnMaxLifetime(5 * time.Minute)
				return db, nil
			}
		}
		log.Printf("[WARN] Attempt %d/%d to connect database failed: %v. Retrying in 2s...", i, retries, err)
		time.Sleep(2 * time.Second)
	}
	return nil, fmt.Errorf("connect db after retries: %w", err)
}
