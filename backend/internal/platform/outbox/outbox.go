// Package outbox provides durable internal events. The only enabled consumer at
// bootstrap is platform.noop.v1; it performs no external delivery.
package outbox

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/gorm"
)

const NoopKind = "platform.noop.v1"
const consumerName = "platform.bootstrap.noop.v1"
const MaxAttempts = 5

var kindPattern = regexp.MustCompile(`^[a-z][a-z0-9_.]{2,127}$`)
var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

type Event struct {
	ID            string     `json:"id"`
	FacilityID    string     `json:"facility_id"`
	Kind          string     `json:"kind"`
	Source        string     `json:"source"`
	CorrelationID string     `json:"correlation_id"`
	Status        string     `json:"status"`
	Attempts      int        `json:"attempts"`
	CreatedAt     time.Time  `json:"created_at"`
	DeliveredAt   *time.Time `json:"delivered_at,omitempty"`
	LastErrorCode *string    `json:"last_error_code,omitempty"`
	LeaseToken    string     `json:"-"`
}

type Input struct {
	FacilityID, Kind, SourceKey string
	Payload                     json.RawMessage
}
type Service struct{ db *gorm.DB }

func New(db *gorm.DB) *Service { return &Service{db: db} }

func NewID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	s := hex.EncodeToString(b[:])
	return s[:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:20] + "-" + s[20:], nil
}

func validateInput(in Input) ([]byte, string, error) {
	if !uuidPattern.MatchString(in.FacilityID) || !kindPattern.MatchString(in.Kind) || strings.TrimSpace(in.SourceKey) == "" || len(in.SourceKey) > 256 {
		return nil, "", errors.New("invalid event identity")
	}
	if len(in.Payload) > 65536 {
		return nil, "", errors.New("event payload exceeds limit")
	}
	var obj map[string]any
	decoder := json.NewDecoder(bytes.NewReader(in.Payload))
	decoder.UseNumber()
	if err := decoder.Decode(&obj); err != nil || obj == nil {
		return nil, "", errors.New("event payload must be an object")
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return nil, "", errors.New("event payload must contain exactly one object")
	}
	canonical, err := json.Marshal(obj)
	if err != nil {
		return nil, "", errors.New("invalid event payload")
	}
	sum := sha256.Sum256(canonical)
	return canonical, hex.EncodeToString(sum[:]), nil
}

// Enqueue must receive the caller's business transaction handle so that data
// and its outbox event commit or roll back together.
func Enqueue(ctx context.Context, tx *gorm.DB, in Input) (string, error) {
	data, hash, err := validateInput(in)
	if err != nil {
		return "", err
	}
	id, err := NewID()
	if err != nil {
		return "", errors.New("create event ID failed")
	}
	result := tx.WithContext(ctx).Exec(`INSERT INTO platform.outbox_events(id,facility_id,kind,source_key,payload,payload_hash,correlation_id) VALUES(?,?,?,?,?::jsonb,?,?) ON CONFLICT(facility_id,kind,source_key) DO NOTHING`, id, in.FacilityID, in.Kind, in.SourceKey, string(data), hash, httpserver.RequestID(ctx))
	if result.Error != nil {
		return "", errors.New("persist event failed")
	}
	if result.RowsAffected == 1 {
		return id, nil
	}
	var existing struct{ ID, PayloadHash string }
	if err := tx.WithContext(ctx).Raw(`SELECT id,payload_hash FROM platform.outbox_events WHERE facility_id=? AND kind=? AND source_key=?`, in.FacilityID, in.Kind, in.SourceKey).Scan(&existing).Error; err != nil || existing.ID == "" {
		return "", errors.New("resolve duplicate event failed")
	}
	if existing.PayloadHash != hash {
		return "", errors.New("event source key was reused with different payload")
	}
	return existing.ID, nil
}

func (s *Service) CreateTest(ctx context.Context, facilityID, sourceKey, actorID string) (string, error) {
	if !uuidPattern.MatchString(actorID) {
		return "", errors.New("test event requires authenticated actor")
	}
	var id string
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		id, err = Enqueue(ctx, tx, Input{FacilityID: facilityID, Kind: NoopKind, SourceKey: sourceKey, Payload: json.RawMessage(`{"synthetic":true}`)})
		if err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Event{ActorID: &actorID, FacilityID: &facilityID, Action: "outbox.test_requested", ObjectType: "outbox_event", ObjectID: id, Outcome: "success", RequestID: httpserver.RequestID(ctx)})
	})
	return id, err
}

func (s *Service) List(ctx context.Context, facilityID string) ([]Event, error) {
	var events []Event
	err := s.db.WithContext(ctx).Raw(`SELECT id,facility_id,kind,split_part(kind,'.',1) AS source,correlation_id,status,attempts,created_at,delivered_at,last_error_code FROM platform.outbox_events WHERE facility_id=? ORDER BY created_at DESC LIMIT 50`, facilityID).Scan(&events).Error
	if events == nil {
		events = []Event{}
	}
	return events, err
}

// Claim only claims the registered internal noop handler. Unknown future
// integration kinds remain pending rather than being falsely marked delivered.
func (s *Service) Claim(ctx context.Context, limit int, lease time.Duration) ([]Event, error) {
	if limit < 1 || limit > 100 || lease < time.Second {
		return nil, errors.New("invalid claim options")
	}
	var events []Event
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`UPDATE platform.outbox_events SET status='dead_letter',last_error_code='attempt_limit',lease_token=NULL,leased_until=NULL WHERE kind=? AND status='processing' AND leased_until<now() AND attempts>=?`, NoopKind, MaxAttempts).Error; err != nil {
			return err
		}
		return tx.Raw(`WITH candidates AS (
SELECT id FROM platform.outbox_events
WHERE kind=? AND attempts<? AND ((status IN ('pending','retry_wait') AND available_at<=now()) OR (status='processing' AND leased_until<now()))
ORDER BY created_at FOR UPDATE SKIP LOCKED LIMIT ?)
UPDATE platform.outbox_events e SET status='processing',attempts=e.attempts+1,lease_token=gen_random_uuid(),leased_until=now()+(? * interval '1 second')
FROM candidates c WHERE e.id=c.id RETURNING e.id,e.facility_id,e.kind,e.status,e.attempts,e.created_at,e.lease_token`, NoopKind, MaxAttempts, limit, int(lease.Seconds())).Scan(&events).Error
	})
	return events, err
}

func (s *Service) ProcessNoop(ctx context.Context, e Event) error {
	if e.Kind != NoopKind {
		return errors.New("handler not enabled")
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		receipt := tx.Exec(`INSERT INTO platform.inbox_receipts(consumer,event_id) VALUES(?,?) ON CONFLICT DO NOTHING`, consumerName, e.ID)
		if receipt.Error != nil {
			return errors.New("persist inbox receipt failed")
		}
		if receipt.RowsAffected == 1 {
			if err := tx.Exec(`INSERT INTO platform.noop_effects(event_id) VALUES(?)`, e.ID).Error; err != nil {
				return errors.New("persist internal effect failed")
			}
		}
		result := tx.Exec(`UPDATE platform.outbox_events SET status='delivered',delivered_at=now(),lease_token=NULL,leased_until=NULL,last_error_code=NULL WHERE id=? AND status='processing' AND lease_token=? AND leased_until>now()`, e.ID, e.LeaseToken)
		if result.Error != nil {
			return errors.New("record event completion failed")
		}
		if result.RowsAffected != 1 {
			return errors.New("event lease lost")
		}
		return nil
	})
}

func (s *Service) Retry(ctx context.Context, e Event) error {
	delay := time.Duration(1<<min(e.Attempts, 8)) * time.Second
	var jitter [1]byte
	if _, err := rand.Read(jitter[:]); err != nil {
		return errors.New("retry jitter unavailable")
	}
	delay += time.Duration(jitter[0]%3) * time.Second
	status := "retry_wait"
	if e.Attempts >= MaxAttempts {
		status = "dead_letter"
	}
	result := s.db.WithContext(ctx).Exec(`UPDATE platform.outbox_events SET status=?,available_at=now()+(? * interval '1 second'),last_error_code='internal_handler_failed',lease_token=NULL,leased_until=NULL WHERE id=? AND status='processing' AND lease_token=? AND leased_until>now()`, status, int(delay.Seconds()), e.ID, e.LeaseToken)
	if result.Error != nil {
		return fmt.Errorf("record event retry failed")
	}
	if result.RowsAffected != 1 {
		return errors.New("event lease lost")
	}
	return nil
}
