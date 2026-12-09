// Package audit records minimal append-only security events. Never pass secrets
// or entire business payloads into Details.
package audit

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"gorm.io/gorm"
)

type Event struct {
	ID         string          `json:"id"`
	ActorID    *string         `json:"actor_id,omitempty"`
	FacilityID *string         `json:"facility_id,omitempty"`
	Action     string          `json:"action"`
	ObjectType string          `json:"object_type"`
	ObjectID   string          `json:"object_id"`
	RequestID  string          `json:"request_id"`
	Outcome    string          `json:"outcome"`
	Details    json.RawMessage `json:"details" gorm:"type:jsonb"`
	OccurredAt time.Time       `json:"occurred_at"`
}

func (Event) TableName() string { return "audit.events" }

func Record(ctx context.Context, tx *gorm.DB, event Event) error {
	if event.Action == "" || event.ObjectType == "" || event.Outcome == "" {
		return fmt.Errorf("audit: action, object type and outcome required")
	}
	if event.ID == "" {
		var err error
		event.ID, err = NewID()
		if err != nil {
			return err
		}
	}
	if len(event.Details) == 0 {
		event.Details = json.RawMessage(`{}`)
	}
	if event.OccurredAt.IsZero() {
		event.OccurredAt = time.Now().UTC()
	}
	return tx.WithContext(ctx).Create(&event).Error
}

func NewID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("secure identifier: %w", err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	h := hex.EncodeToString(b[:])
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:], nil
}
