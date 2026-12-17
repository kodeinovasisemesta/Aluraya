package finance

import (
	"errors"
	"net/http"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/httpserver"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

// The normal service can only call narrow database commands. Direct table writers
// for the original migrator-level experiments are compiled only in tagged tests.
type ledgerWriter interface {
	authorize(*gorm.DB, identityapi.Principal, string) error
	priorPost(*gorm.DB, string, string, string, *nativePostRequest) error
	post(*gorm.DB, identityapi.Principal, nativePostingInput, Journal, GLOwner, string, string, string) error
	reverse(*gorm.DB, identityapi.Principal, reversalProposalExecutionInput, ReversalProposal, string) (string, error)
}
type approvedLedgerWriter struct{}

func (approvedLedgerWriter) authorize(tx *gorm.DB, p identityapi.Principal, permission string) error {
	if p.RoleCode != "finance_poster" || !p.HasPermission(permission) || !p.HasPermission("finance.read") || !p.MFAEnabled || !p.MFAAuthenticated {
		return forbidden("Petugas pembukuan dengan autentikasi dua langkah diperlukan.")
	}
	if err := p.BindVerifiedSession(tx); err != nil {
		return err
	}
	// Check before reading any previous result, including a retry after revocation.
	return commandError(tx.Exec("SELECT finance.authorize_ledger_command(?,?,?)", p.FacilityID, p.ID, permission).Error)
}
func commandError(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.ConstraintName == "ledger_correction_conflict" {
		return conflict("Sumber sudah dikoreksi atau dibalik. Rekonsiliasi jurnal asal sebelum melanjutkan.")
	}
	var state interface{ SQLState() string }
	if errors.As(err, &state) && state.SQLState() == "42501" {
		return forbidden("Sesi atau izin pembukuan sudah tidak berlaku.")
	}
	return err
}
func (approvedLedgerWriter) priorPost(tx *gorm.DB, facility, actor, key string, dest *nativePostRequest) error {
	q := tx.Raw("SELECT * FROM finance.post_receipt(?,?,?)", facility, actor, key).Scan(dest)
	if q.Error != nil {
		return commandError(q.Error)
	}
	if q.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}
func independentExecutor(actor string, created, edited string, submitted, reviewed *string, date time.Time) error {
	if submitted == nil || reviewed == nil || actor == created || actor == edited || actor == *submitted || actor == *reviewed {
		return forbidden("Petugas pembukuan harus berbeda dari pembuat, editor, pengaju, dan pemeriksa.")
	}
	if date.Format("2006-01-02") > time.Now().In(time.FixedZone("WIB", 7*3600)).Format("2006-01-02") {
		return conflict("Tanggal akuntansi belum tiba.")
	}
	return nil
}
func (approvedLedgerWriter) post(tx *gorm.DB, p identityapi.Principal, in nativePostingInput, j Journal, _ GLOwner, hash, entry, binding string) error {
	if err := independentExecutor(p.ID, j.CreatedBy, j.LastEditedBy, j.SubmittedBy, j.ReviewedBy, j.AccountingDate); err != nil {
		return err
	}
	return commandError(tx.Exec("SELECT finance.book_journal(?,?,?,?,?,?,?,?,?)", p.FacilityID, p.ID, j.ID, in.ExpectedVersion, in.RequestKey, hash, entry, binding, in.RequestID).Error)
}
func (approvedLedgerWriter) reverse(tx *gorm.DB, p identityapi.Principal, in reversalProposalExecutionInput, v ReversalProposal, hash string) (string, error) {
	if err := independentExecutor(p.ID, v.CreatedBy, v.LastEditedBy, v.SubmittedBy, v.ReviewedBy, v.AccountingDate); err != nil {
		return "", err
	}
	id, err := audit.NewID()
	if err != nil {
		return "", err
	}
	err = commandError(tx.Exec("SELECT finance.book_reversal(?,?,?,?,?,?,?,?)", p.FacilityID, p.ID, v.ID, in.ExpectedVersion, in.RequestKey, hash, id, in.RequestID).Error)
	return id, err
}

type ledgerCommandInput struct {
	Version    int64  `json:"version"`
	RequestKey string `json:"request_key"`
}

func (s *Service) bookJournal(w http.ResponseWriter, r *http.Request) {
	var in ledgerCommandInput
	if !decode(w, r, &in) {
		return
	}
	out, err := s.postNativeJournal(r.Context(), nativePostingInput{JournalID: r.PathValue("id"), ExpectedVersion: in.Version, RequestKey: in.RequestKey, RequestID: httpserver.RequestID(r.Context())})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, map[string]any{"entry_id": out.EntryID, "replayed": out.Replayed})
}
func (s *Service) bookReversal(w http.ResponseWriter, r *http.Request) {
	var in ledgerCommandInput
	if !decode(w, r, &in) {
		return
	}
	out, err := s.executeReversalProposal(r.Context(), reversalProposalExecutionInput{ProposalID: r.PathValue("id"), ExpectedVersion: in.Version, RequestKey: in.RequestKey, RequestID: httpserver.RequestID(r.Context())})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, map[string]any{"reversal_id": out.ReversalID, "replayed": out.Replayed})
}
