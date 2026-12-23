// Package printing records every print and reprint of a document (B1). The
// module that owns a document checks access first, then calls Record inside
// its own transaction. Only the fact of printing is stored, never the content.
package printing

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"aluraya/backend/internal/platform/audit"
	"gorm.io/gorm"
)

// Kinds lists the printable documents; the database enforces the same list.
var Kinds = map[string]bool{
	"registration_slip": true, "patient_label": true, "queue_ticket": true,
	"receipt": true, "invoice": true, "lab_result": true, "radiology_result": true,
	"discharge_plan": true, "income_statement": true, "balance_sheet": true,
	"account_ledger": true, "journal_report": true, "outpatient_report": true,
}

var ErrKind = errors.New("printing: unknown document kind")

// MaxCopies bounds the copies of one print, such as a sheet of patient labels.
const MaxCopies = 20

var ErrCopies = errors.New("printing: copies out of range")

// DecodeCopies reads an optional {"copies": n} body; an empty body means one copy.
func DecodeCopies(r *http.Request) (int, error) {
	var in struct {
		Copies *int `json:"copies"`
	}
	dec := json.NewDecoder(io.LimitReader(r.Body, 1024))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil && !errors.Is(err, io.EOF) {
		return 0, ErrCopies
	}
	if in.Copies == nil {
		return 1, nil
	}
	if *in.Copies < 1 || *in.Copies > MaxCopies {
		return 0, ErrCopies
	}
	return *in.Copies, nil
}

// Receipt tells the printed page which copy it is.
type Receipt struct {
	Sequence  int       `json:"sequence"`
	Copies    int       `json:"copies"`
	Reprint   bool      `json:"reprint"`
	PrintedAt time.Time `json:"printed_at"`
	PrintedBy string    `json:"printed_by"`
}

type documentPrint struct {
	ID           string
	FacilityID   string
	DocumentKind string
	ObjectID     string
	Sequence     int
	PrintedBy    string
	PrintedAt    time.Time
	RequestID    string
	Copies       int
}

func (documentPrint) TableName() string { return "audit.document_prints" }

// Record numbers the print per document and writes an audit event. The first
// print is "document.print"; every later one is "document.reprint".
func Record(ctx context.Context, tx *gorm.DB, facility, actor, kind, objectID, requestID string, copies int, now time.Time) (Receipt, error) {
	if !Kinds[kind] {
		return Receipt{}, ErrKind
	}
	if copies < 1 || copies > MaxCopies {
		return Receipt{}, ErrCopies
	}
	db := tx.WithContext(ctx)
	if err := db.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))", "print:"+facility+":"+kind+":"+objectID).Error; err != nil {
		return Receipt{}, err
	}
	var last int
	if err := db.Raw("SELECT COALESCE(max(sequence),0) FROM audit.document_prints WHERE facility_id=? AND document_kind=? AND object_id=?", facility, kind, objectID).Scan(&last).Error; err != nil {
		return Receipt{}, err
	}
	id, err := audit.NewID()
	if err != nil {
		return Receipt{}, err
	}
	if len(requestID) > 128 {
		requestID = requestID[:128]
	}
	now = now.UTC()
	row := documentPrint{ID: id, FacilityID: facility, DocumentKind: kind, ObjectID: objectID, Sequence: last + 1, PrintedBy: actor, PrintedAt: now, RequestID: requestID, Copies: copies}
	if err := db.Create(&row).Error; err != nil {
		return Receipt{}, err
	}
	action := "document.print"
	if row.Sequence > 1 {
		action = "document.reprint"
	}
	details, _ := json.Marshal(map[string]any{"document": kind, "sequence": row.Sequence, "copies": copies})
	if err := audit.Record(ctx, db, audit.Event{ActorID: &actor, FacilityID: &facility, Action: action, ObjectType: kind, ObjectID: objectID, RequestID: requestID, Outcome: "success", Details: details, OccurredAt: now}); err != nil {
		return Receipt{}, err
	}
	var name string
	if err := db.Raw("SELECT name FROM iam.users WHERE id=?", actor).Scan(&name).Error; err != nil {
		return Receipt{}, err
	}
	return Receipt{Sequence: row.Sequence, Copies: copies, Reprint: row.Sequence > 1, PrintedAt: now, PrintedBy: name}, nil
}
