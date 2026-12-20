package database

import (
	"fmt"
	"log"
	"time"

	"github.com/Embeded-playground/Goparkir/internal/domain"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// MigrateSchema creates/aligns all tables and indexes (idempotent).
// Single source of truth for DB schema used by gateway/vision/web.
func MigrateSchema(db *gorm.DB) error {
	log.Println("[INFO] Aligning DB schema (AutoMigrate, idempotent)...")
	if err := db.AutoMigrate(
		&domain.User{},
		&domain.ParkingSlot{},
		&domain.ParkingSession{},
		&domain.TelemetryLog{},
		&domain.SystemSetting{},
	); err != nil {
		return fmt.Errorf("auto-migrate: %w", err)
	}
	ensureIndexes(db)
	return nil
}

// SeedAll runs schema migration then inserts baseline master data (idempotent).
// Safe to call on every startup and from standalone cmd/seed.
func SeedAll(db *gorm.DB) error {
	if err := MigrateSchema(db); err != nil {
		return err
	}
	u, err := seedUsers(db)
	if err != nil {
		return err
	}
	s, err := seedParkingSlots(db)
	if err != nil {
		return err
	}
	k, err := seedSystemSettings(db)
	if err != nil {
		return err
	}
	if u+s+k > 0 {
		log.Printf("[INFO] Baseline seed applied (users=%d, slots=%d, settings=%d).", u, s, k)
	} else {
		log.Println("[INFO] Database ready (schema aligned, baseline already present).")
	}
	return nil
}

func ensureIndexes(db *gorm.DB) {
	stmts := []string{
		"CREATE INDEX IF NOT EXISTS idx_parking_slots_status ON parking_slots(status)",
		"CREATE INDEX IF NOT EXISTS idx_parking_slots_camera_id ON parking_slots(camera_id)",
		"CREATE INDEX IF NOT EXISTS idx_parking_sessions_slot_id ON parking_sessions(slot_id)",
		"CREATE INDEX IF NOT EXISTS idx_telemetry_logs_recorded_at ON telemetry_logs(recorded_at)",
		// idempoten: pertahankan riwayat session saat slot dihapus (slot_id jadi NULL)
		`DO $$
BEGIN
	IF EXISTS (
		SELECT 1 FROM information_schema.columns
		WHERE table_name='parking_sessions' AND column_name='slot_id' AND is_nullable='NO'
	) THEN
		ALTER TABLE parking_sessions ALTER COLUMN slot_id DROP NOT NULL;
	END IF;
END $$;`,
		`DO $$
BEGIN
	IF EXISTS (
		SELECT 1 FROM information_schema.columns
		WHERE table_name='parking_slots' AND column_name='camera_id'
	) THEN
		UPDATE parking_slots SET camera_id = 'cam01' WHERE camera_id IS NULL OR camera_id = '';
	END IF;
END $$;`,
	}
	for _, stmt := range stmts {
		if err := db.Exec(stmt).Error; err != nil {
			log.Printf("[WARN] ensure index/migration: %v", err)
		}
	}
}

func seedUsers(db *gorm.DB) (int, error) {
	type seedUser struct {
		id, name, email, password string
		role                      domain.Role
	}
	users := []seedUser{
		{id: "u-admin-01", name: "Super Admin", email: "admin@goparkir.ac.id", password: "admin123", role: domain.RoleSuperAdmin},
		{id: "u-operator-01", name: "Operator Lapangan", email: "operator@goparkir.ac.id", password: "operator123", role: domain.RoleOperator},
		{id: "u-auditor-01", name: "Auditor Sarpras", email: "auditor@goparkir.ac.id", password: "auditor123", role: domain.RoleAuditor},
	}
	created := 0
	for _, su := range users {
		var existing int64
		if err := db.Model(&domain.User{}).Where("email = ?", su.email).Count(&existing).Error; err != nil {
			return created, fmt.Errorf("check user %s: %w", su.email, err)
		}
		if existing > 0 {
			continue
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(su.password), 12)
		if err != nil {
			return created, fmt.Errorf("hash password %s: %w", su.email, err)
		}
		now := time.Now().UTC()
		user := domain.User{
			ID:             su.id,
			Name:           su.name,
			Email:          su.email,
			PasswordHash:   string(hash),
			Role:           su.role,
			Status:         domain.UserStatusActive,
			AvatarInitials: initials(su.name),
			CreatedAt:      now,
			UpdatedAt:      now,
		}
		if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&user).Error; err != nil {
			return created, fmt.Errorf("seed user %s: %w", su.email, err)
		}
		created++
		log.Printf("[INFO] Seeded user: %s (%s)", su.email, su.role)
	}
	return created, nil
}

func initials(name string) string {
	r := []rune(name)
	if len(r) == 0 {
		return "U"
	}
	// simple: first letters of up to 2 words
	out := make([]rune, 0, 2)
	start := true
	for _, c := range r {
		if c == ' ' || c == '\t' {
			start = true
			continue
		}
		if start {
			if c >= 'a' && c <= 'z' {
				c = c - 'a' + 'A'
			}
			out = append(out, c)
			start = false
			if len(out) == 2 {
				break
			}
		}
	}
	if len(out) == 0 {
		return "U"
	}
	return string(out)
}

func seedParkingSlots(db *gorm.DB) (int, error) {
	var count int64
	if err := db.Model(&domain.ParkingSlot{}).Count(&count).Error; err != nil {
		return 0, fmt.Errorf("count parking_slots: %w", err)
	}
	if count > 0 {
		return 0, nil
	}
	now := time.Now().UTC()
	slots := baselineSlots(now)
	if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&slots).Error; err != nil {
		return 0, fmt.Errorf("seed parking_slots: %w", err)
	}
	log.Printf("[INFO] Seeded default %d parking bays (Slot_1..Slot_15).", len(slots))
	return len(slots), nil
}

func baselineSlots(now time.Time) []domain.ParkingSlot {
	// 15 slots, 5 columns x 3 rows, clean grid within 1920x1080.
	// Polygon points are convex CCW: TL, TR, BR, BL.
	type rowDef struct {
		sector string
		weight int
		y1, y2 int
	}
	rows := []rowDef{
		{sector: "Baris Depan", weight: 1, y1: 250, y2: 430},
		{sector: "Baris Tengah", weight: 2, y1: 480, y2: 660},
		{sector: "Baris Belakang", weight: 3, y1: 710, y2: 890},
	}
	xs := [][2]int{{180, 420}, {470, 710}, {760, 1000}, {1050, 1290}, {1340, 1580}}
	slots := make([]domain.ParkingSlot, 0, 15)
	n := 1
	for _, row := range rows {
		for _, x := range xs {
			id := fmt.Sprintf("Slot_%d", n)
			name := fmt.Sprintf("Slot %02d", n)
			cx := (x[0] + x[1]) / 2
			cy := (row.y1 + row.y2) / 2
			slots = append(slots, domain.ParkingSlot{
				ID:             id,
				Name:           name,
				Sector:         row.sector,
				Status:         domain.SlotStatusAvailable,
				IsOccupied:     false,
				Confidence:     0.00,
				GroundPoint:    fmt.Sprintf("[%d, %d]", cx, cy),
				Polygon:        domain.Polygon{{x[0], row.y1}, {x[1], row.y1}, {x[1], row.y2}, {x[0], row.y2}},
				StateLocked:    false,
				Notes:          "",
				DistanceWeight: row.weight,
				UpdatedAt:      now,
			})
			n++
		}
	}
	return slots
}

func seedSystemSettings(db *gorm.DB) (int, error) {
	defaults := map[string]string{
		"carvision_base_url":             "http://127.0.0.1:8000",
		"go_backend_base_url":            "http://localhost:8080",
		"webhook_url":                    "http://127.0.0.1:8080/webhooks/carvision",
		"model_weights":                  "yolo26m.pt",
		"detection_confidence_threshold": "0.50",
		"temporal_buffer_size":           "15",
		"frame_interval_ms":              "333",
		"slots_cache_ttl_seconds":        "30",
		"webhook_timeout_seconds":        "5",
		"microservice_gateway_status":    "active",
		"microservice_vision_status":     "active",
		"microservice_web_status":        "active",
	}
	now := time.Now().UTC()
	created := 0
	for k, v := range defaults {
		setting := domain.SystemSetting{Key: k, Value: v, UpdatedAt: now}
		// idempotent: insert only when missing
		res := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&setting)
		if res.Error != nil {
			return created, fmt.Errorf("seed system_setting %s: %w", k, res.Error)
		}
		if res.RowsAffected > 0 {
			created++
		}
	}
	return created, nil
}
