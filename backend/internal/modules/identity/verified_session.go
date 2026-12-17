package identity

import (
	"errors"
	"gorm.io/gorm"
)

// BindVerifiedSession pins the authenticated session to the caller's transaction.
// The token never leaves Identity. The DB command checks the transaction-local
// fingerprint again while locking the current role, account and session.
func (p Principal) BindVerifiedSession(tx *gorm.DB) error {
	if _, ok := tx.Statement.ConnPool.(gorm.TxCommitter); !ok || p.sessionHash == "" || !p.MFAAuthenticated || !p.MFAEnabled {
		return errors.New("verified session and transaction required")
	}
	return tx.Exec("SELECT set_config('aluraya.session_hash', ?, true)", p.sessionHash).Error
}
