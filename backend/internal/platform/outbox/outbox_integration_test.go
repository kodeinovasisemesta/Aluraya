package outbox

import (
	"context"
	"errors"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"aluraya/backend/internal/platform/database"
	"gorm.io/gorm"
)

func TestDurableOutboxAtomicityIdempotencyAndLeaseRecovery(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to an isolated migrated _test database")
	}
	u, err := url.Parse(dsn)
	if err != nil || !strings.HasSuffix(u.Path, "_test") {
		t.Skip("outbox mutating test only runs against an explicit _test database")
	}
	gdb, db, err := database.Open(dsn)
	if err != nil {
		t.Fatal("test database unavailable")
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := database.Ready(ctx, db, 5); err != nil {
		t.Fatal(err)
	}
	facility, err := NewID()
	if err != nil {
		t.Fatal(err)
	}
	var rolledBackID string
	sentinel := errors.New("business write failed")
	err = gdb.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		rolledBackID, err = Enqueue(ctx, tx, Input{FacilityID: facility, Kind: NoopKind, SourceKey: "rollback", Payload: []byte(`{}`)})
		if err != nil {
			return err
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatal(err)
	}
	var count int64
	if err := gdb.Raw(`SELECT count(*) FROM platform.outbox_events WHERE id=?`, rolledBackID).Scan(&count).Error; err != nil || count != 0 {
		t.Fatal("rolled-back event persisted")
	}
	svc := New(gdb)
	id, err := svc.CreateTest(ctx, facility, "dedup", facility)
	if err != nil {
		t.Fatal(err)
	}
	duplicate, err := svc.CreateTest(ctx, facility, "dedup", facility)
	if err != nil || duplicate != id {
		t.Fatal("identical input failed idempotency")
	}
	err = gdb.Transaction(func(tx *gorm.DB) error {
		_, err := Enqueue(ctx, tx, Input{FacilityID: facility, Kind: NoopKind, SourceKey: "dedup", Payload: []byte(`{"different":true}`)})
		return err
	})
	if err == nil {
		t.Fatal("source key accepted with different payload")
	}
	// This isolated test database has no production queues. Claim the synthetic
	// event, expire its lease, reclaim it, and reject the stale worker.
	claimed, err := svc.Claim(ctx, 100, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	var first Event
	for _, e := range claimed {
		if e.ID == id {
			first = e
		}
	}
	if first.ID == "" {
		t.Fatal("event was not claimed")
	}
	if err := gdb.Exec(`UPDATE platform.outbox_events SET leased_until=now()-interval '1 second' WHERE id=?`, id).Error; err != nil {
		t.Fatal(err)
	}
	reclaimed, err := svc.Claim(ctx, 100, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	var second Event
	for _, e := range reclaimed {
		if e.ID == id {
			second = e
		}
	}
	if second.ID == "" || second.LeaseToken == first.LeaseToken {
		t.Fatal("expired lease was not renewed")
	}
	if err := svc.ProcessNoop(ctx, first); err == nil {
		t.Fatal("stale worker committed effect")
	}
	if err := svc.ProcessNoop(ctx, second); err != nil {
		t.Fatal(err)
	}
	if err := svc.ProcessNoop(ctx, second); err == nil {
		t.Fatal("completed lease processed twice")
	}
	if err := gdb.Raw(`SELECT count(*) FROM platform.noop_effects WHERE event_id=?`, id).Scan(&count).Error; err != nil || count != 1 {
		t.Fatalf("expected one effect, got %d", count)
	}
	var status string
	if err := gdb.Raw(`SELECT status FROM platform.outbox_events WHERE id=?`, id).Scan(&status).Error; err != nil || status != "delivered" {
		t.Fatal("event was not marked delivered")
	}
	var externalID string
	if err := gdb.Transaction(func(tx *gorm.DB) error {
		var err error
		externalID, err = Enqueue(ctx, tx, Input{FacilityID: facility, Kind: "satusehat.unregistered.v1", SourceKey: "external-disabled", Payload: []byte(`{"synthetic":true}`)})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Claim(ctx, 100, time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := gdb.Raw(`SELECT status FROM platform.outbox_events WHERE id=?`, externalID).Scan(&status).Error; err != nil || status != "pending" {
		t.Fatal("unregistered external event must remain pending")
	}

	exhaustedID, err := svc.CreateTest(ctx, facility, "attempt-limit", facility)
	if err != nil {
		t.Fatal(err)
	}
	if err := gdb.Exec(`UPDATE platform.outbox_events SET status='processing',attempts=?,lease_token=gen_random_uuid(),leased_until=now()-interval '1 second' WHERE id=?`, MaxAttempts, exhaustedID).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Claim(ctx, 100, time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := gdb.Raw(`SELECT status FROM platform.outbox_events WHERE id=?`, exhaustedID).Scan(&status).Error; err != nil || status != "dead_letter" {
		t.Fatal("expired final attempt must dead-letter")
	}
}
