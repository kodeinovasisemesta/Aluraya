package printing

import (
	"context"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"aluraya/backend/internal/platform/audit"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestRecordNumbersPrintsAndAudits(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires migrated disposable _test database")
	}
	if u, err := url.Parse(dsn); err != nil || !strings.HasSuffix(u.Path, "_test") {
		t.Fatal("requires disposable _test database")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	pool, _ := db.DB()
	defer pool.Close()
	tx := db.Begin()
	defer tx.Rollback()
	id := func() string {
		v, err := audit.NewID()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	fac, actor, doc := id(), id(), id()
	if err := tx.Exec(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active,mfa_secret) VALUES(?,?,'Petugas Cetak','unused','admin',?,?,true,'synthetic')`, actor, actor+"@example.test", fac, id()).Error; err != nil {
		t.Fatal(err)
	}
	ctx, now := context.Background(), time.Now()
	if _, err := Record(ctx, tx, fac, actor, "unknown", doc, "r0", 1, now); err != ErrKind {
		t.Fatalf("unknown kind: %v", err)
	}
	first, err := Record(ctx, tx, fac, actor, "registration_slip", doc, "r1", 1, now)
	if err != nil || first.Sequence != 1 || first.Reprint || first.PrintedBy != "Petugas Cetak" {
		t.Fatalf("first print %+v %v", first, err)
	}
	second, err := Record(ctx, tx, fac, actor, "registration_slip", doc, "r2", 1, now)
	if err != nil || second.Sequence != 2 || !second.Reprint {
		t.Fatalf("reprint %+v %v", second, err)
	}
	other, err := Record(ctx, tx, fac, actor, "queue_ticket", doc, "r3", 4, now)
	if err != nil || other.Sequence != 1 || other.Copies != 4 {
		t.Fatalf("numbering is per document kind: %+v %v", other, err)
	}
	if _, err := Record(ctx, tx, fac, actor, "patient_label", doc, "r4", MaxCopies+1, now); err != ErrCopies {
		t.Fatalf("too many copies: %v", err)
	}
	var actions []string
	if err := tx.Raw(`SELECT action FROM audit.events WHERE facility_id=? AND object_id=? ORDER BY request_id`, fac, doc).Scan(&actions).Error; err != nil {
		t.Fatal(err)
	}
	if strings.Join(actions, ",") != "document.print,document.reprint,document.print" {
		t.Fatalf("audit actions %v", actions)
	}
}
