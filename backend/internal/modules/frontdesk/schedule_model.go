package frontdesk

import (
	"encoding/json"
	"time"
)

type Schedule struct {
	ID                string          `json:"id"`
	FacilityID        string          `json:"facility_id"`
	Code              string          `json:"code"`
	Name              string          `json:"name"`
	UnitID            string          `json:"unit_id"`
	DoctorStaffID     string          `json:"doctor_staff_id"`
	ActionCode        string          `json:"action_code"`
	StartsAt          time.Time       `json:"starts_at"`
	EndsAt            time.Time       `json:"ends_at"`
	EquipmentID       *string         `json:"equipment_id,omitempty"`
	EquipmentCode     string          `json:"equipment_code,omitempty" gorm:"->"`
	EquipmentName     string          `json:"equipment_name,omitempty" gorm:"->"`
	EquipmentLocation string          `json:"equipment_location,omitempty" gorm:"->"`
	EquipmentBlocked  bool            `json:"equipment_blocked,omitempty" gorm:"->"`
	Quota             int             `json:"quota"`
	Status            string          `json:"status"`
	Version           int64           `json:"version"`
	UnitSnapshot      json.RawMessage `json:"unit_snapshot" gorm:"type:jsonb"`
	DoctorSnapshot    json.RawMessage `json:"doctor_snapshot" gorm:"type:jsonb"`
	ChangeReason      string          `json:"change_reason"`
	PublishedAt       *time.Time      `json:"published_at"`
	CreatedBy         string          `json:"created_by"`
	UpdatedBy         string          `json:"updated_by"`
	CreatedAt         time.Time       `json:"created_at"`
	UpdatedAt         time.Time       `json:"updated_at"`
}

func (Schedule) TableName() string { return "frontdesk.schedules" }

type ScheduleInput struct {
	Version       int64     `json:"version"`
	Code          string    `json:"code"`
	Name          string    `json:"name"`
	UnitID        string    `json:"unit_id"`
	DoctorStaffID string    `json:"doctor_staff_id"`
	ActionCode    string    `json:"action_code"`
	StartsAt      time.Time `json:"starts_at"`
	EndsAt        time.Time `json:"ends_at"`
	EquipmentID   string    `json:"equipment_id"`
	Quota         int       `json:"quota"`
	Reason        string    `json:"reason"`
}
type ScheduleAction struct {
	Version int64  `json:"version"`
	Reason  string `json:"reason"`
}
type Leave struct {
	ID            string     `json:"id"`
	FacilityID    string     `json:"facility_id"`
	DoctorStaffID string     `json:"doctor_staff_id"`
	StartsAt      time.Time  `json:"starts_at"`
	EndsAt        time.Time  `json:"ends_at"`
	Reason        string     `json:"reason"`
	Status        string     `json:"status"`
	Version       int64      `json:"version"`
	CreatedBy     string     `json:"created_by"`
	RevokedBy     *string    `json:"revoked_by"`
	RevokedAt     *time.Time `json:"revoked_at"`
	RevokeReason  *string    `json:"revoke_reason"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

func (Leave) TableName() string { return "frontdesk.leaves" }

type LeaveInput struct {
	DoctorStaffID string    `json:"doctor_staff_id"`
	StartsAt      time.Time `json:"starts_at"`
	EndsAt        time.Time `json:"ends_at"`
	Reason        string    `json:"reason"`
}
