package domain

import (
	"time"
)

// Role defines the authorization level for staff accounts.
type Role string

const (
	RoleSuperAdmin Role = "Super Administrator"
	RoleOperator   Role = "Operator Lapangan"
	RoleAuditor    Role = "Auditor Sarpras"
)

// UserStatus defines whether an account is active or disabled.
type UserStatus string

const (
	UserStatusActive   UserStatus = "active"
	UserStatusInactive UserStatus = "inactive"
)

// User represents an administrative or operational staff member.
type User struct {
	ID             string     `json:"id" gorm:"primaryKey;type:varchar(64)"`
	Name           string     `json:"name" gorm:"type:varchar(128);not null"`
	Email          string     `json:"email" gorm:"type:varchar(128);uniqueIndex;not null"`
	PasswordHash   string     `json:"-" gorm:"type:varchar(255);not null"`
	Role           Role       `json:"role" gorm:"type:varchar(64);not null"`
	Status         UserStatus `json:"status" gorm:"type:varchar(32);not null;default:'active'"`
	AvatarInitials string     `json:"avatar_initials" gorm:"type:varchar(8)"`
	LastActiveAt   *time.Time `json:"last_active_at" gorm:"type:timestamptz"`
	CreatedAt      time.Time  `json:"created_at" gorm:"type:timestamptz;not null;default:CURRENT_TIMESTAMP"`
	UpdatedAt      time.Time  `json:"updated_at" gorm:"type:timestamptz;not null;default:CURRENT_TIMESTAMP"`
}
