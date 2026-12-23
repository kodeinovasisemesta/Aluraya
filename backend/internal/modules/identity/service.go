// Package identity implements the development platform's real session and access
// controls. Clinical privilege/MPI resolution remain separate domain contracts.
package identity

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"aluraya/backend/internal/platform/audit"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Config struct {
	Environment           string
	SessionTTL            time.Duration
	TrustedOrigins        []string
	EncryptionKey         []byte
	RequireAdminMFA       bool
	LocalDemoPasswordOnly bool
	// TrustedProxies are web proxy addresses allowed to forward the browser's
	// address (TRUSTED_PROXY_CIDRS). Empty: login limits use the peer address.
	TrustedProxies []netip.Prefix
}

func ConfigFromEnv() (Config, error) {
	c := Config{Environment: os.Getenv("APP_ENV"), SessionTTL: 8 * time.Hour, RequireAdminMFA: true}
	if c.Environment == "" {
		c.Environment = "development"
	}
	key, err := base64.StdEncoding.DecodeString(os.Getenv("IDENTITY_ENCRYPTION_KEY"))
	if err != nil || len(key) != 32 {
		return c, errors.New("IDENTITY_ENCRYPTION_KEY must be a base64-encoded 32-byte key")
	}
	c.EncryptionKey = key
	origins := os.Getenv("TRUSTED_ORIGINS")
	if origins == "" && c.Environment != "production" {
		origins = "http://localhost:3000,http://127.0.0.1:3000"
	}
	for _, o := range strings.Split(origins, ",") {
		if strings.TrimSpace(o) != "" {
			c.TrustedOrigins = append(c.TrustedOrigins, strings.TrimSpace(o))
		}
	}
	if v := os.Getenv("SESSION_TTL"); v != "" {
		c.SessionTTL, err = time.ParseDuration(v)
		if err != nil {
			return c, errors.New("invalid SESSION_TTL")
		}
	}
	if v := os.Getenv("REQUIRE_ADMIN_MFA"); v != "" {
		c.RequireAdminMFA, err = strconv.ParseBool(v)
		if err != nil {
			return c, errors.New("invalid REQUIRE_ADMIN_MFA")
		}
	}
	if c.TrustedProxies, err = parseTrustedProxies(os.Getenv("TRUSTED_PROXY_CIDRS")); err != nil {
		return c, err
	}
	if v := os.Getenv("LOCAL_DEMO_PASSWORD_ONLY"); v != "" {
		c.LocalDemoPasswordOnly, err = strconv.ParseBool(v)
		if err != nil {
			return c, errors.New("invalid LOCAL_DEMO_PASSWORD_ONLY")
		}
		if c.LocalDemoPasswordOnly && os.Getenv("APP_ENV") != "development" {
			return c, errors.New("local demo login requires explicit APP_ENV=development")
		}
	}
	return c, c.validate()
}

func (c Config) validate() error {
	if c.LocalDemoPasswordOnly && c.Environment != "development" {
		return errors.New("password-only demo login is restricted to development")
	}
	if len(c.EncryptionKey) != 32 {
		return errors.New("identity encryption key must contain 32 bytes")
	}
	if c.SessionTTL < 5*time.Minute || c.SessionTTL > 24*time.Hour {
		return errors.New("session TTL must be between 5 minutes and 24 hours")
	}
	if len(c.TrustedOrigins) == 0 {
		return errors.New("trusted origins required")
	}
	for _, o := range c.TrustedOrigins {
		u, err := url.Parse(o)
		if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.RawQuery != "" || u.Fragment != "" || u.Path != "" || u.User != nil {
			return errors.New("trusted origin must be an exact HTTP(S) origin")
		}
		if c.LocalDemoPasswordOnly {
			switch strings.ToLower(u.Hostname()) {
			case "localhost", "127.0.0.1", "::1":
			default:
				return errors.New("local demo login requires loopback origins")
			}
		}
		if c.Environment == "production" && u.Scheme != "https" {
			return errors.New("production origins require HTTPS")
		}
	}
	if c.Environment == "production" && !c.RequireAdminMFA {
		return errors.New("production requires administrator MFA")
	}
	return nil
}

type User struct {
	ID               string          `json:"id"`
	Email            string          `json:"email"`
	Name             string          `json:"name"`
	Role             string          `json:"role"`
	FacilityID       string          `json:"facility_id"`
	UnitID           string          `json:"unit_id"`
	Active           bool            `json:"active"`
	PasswordHash     string          `json:"-"`
	MFASecret        string          `json:"-"`
	MFAPendingSecret string          `json:"-"`
	MFALastStep      int64           `json:"-"`
	RecoveryHashes   json.RawMessage `json:"-" gorm:"type:jsonb"`
	Permissions      json.RawMessage `json:"-" gorm:"type:jsonb"`
	CreatedAt        time.Time       `json:"created_at"`
	UpdatedAt        time.Time       `json:"updated_at"`
}

func (User) TableName() string { return "iam.users" }

type userView struct {
	ID         string `json:"id"`
	Email      string `json:"email"`
	Name       string `json:"name"`
	Role       string `json:"role"`
	FacilityID string `json:"facility_id"`
	UnitID     string `json:"unit_id"`
	Active     bool   `json:"active"`
	MFAEnabled bool   `json:"mfa_enabled"`
	RoleName   string `json:"role_name,omitempty"`
	// Permissions is the account's own menu selection; null = follows its role.
	Permissions []string `json:"permissions"`
}

func publicUser(u User) userView {
	return userView{u.ID, u.Email, u.Name, u.Role, u.FacilityID, u.UnitID, u.Active, u.MFASecret != "", "", decodeList(u.Permissions)}
}

type session struct {
	TokenHash        string `gorm:"primaryKey"`
	UserID           string
	MFAAuthenticated bool
	ExpiresAt        time.Time
	CreatedAt        time.Time
}

func (session) TableName() string { return "iam.sessions" }

type Principal struct {
	ID               string
	Email            string
	Name             string
	Role             string
	FacilityID       string
	UnitID           string
	MFAEnabled       bool
	MFAAuthenticated bool
	// RoleCode/RoleName are the assigned role; Role is its base role used by
	// actor checks. Permissions, when set, are the resolved effective grants.
	RoleCode              string
	RoleName              string
	Permissions           []string
	token                 string
	sessionHash           string
	localDemoPasswordOnly bool
}

func principal(u User, sess session, token string) Principal {
	return Principal{ID: u.ID, Email: u.Email, Name: u.Name, Role: u.Role, RoleCode: u.Role, RoleName: u.Role, FacilityID: u.FacilityID, UnitID: u.UnitID, MFAEnabled: u.MFASecret != "", MFAAuthenticated: sess.MFAAuthenticated, token: token, sessionHash: sess.TokenHash}
}

type principalKey struct{}

func PrincipalFromContext(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(Principal)
	return p, ok
}

type Service struct {
	db        *gorm.DB
	cfg       Config
	dummyHash string
	now       func() time.Time
}

func New(db *gorm.DB, cfg Config) (*Service, error) {
	if db == nil {
		return nil, errors.New("identity database required")
	}
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	dummy, err := bcrypt.GenerateFromPassword([]byte("invalid-account-dummy-password-32"), 12)
	if err != nil {
		return nil, err
	}
	return &Service{db: db, cfg: cfg, dummyHash: string(dummy), now: func() time.Time { return time.Now().UTC() }}, nil
}

func normalizedEmail(email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || len(email) > 254 {
		return "", errors.New("invalid email")
	}
	return email, nil
}
func roleValid(role string) bool {
	return role == "admin" || role == "clinician" || role == "viewer" || role == "billing_viewer" || role == "billing_return_maker" || role == "billing_return_reviewer" || role == "billing_cashier" || role == "billing_shift_reviewer" || role == "billing_invoice_officer" || role == "billing_invoice_void_reviewer" || financeRole(role) || supplyRole(role) || workforceRole(role)
}

// Finance roles always require MFA, including development when the legacy
// admin MFA option is disabled. Existing role behavior remains configurable.
func financeRole(role string) bool {
	return role == "finance_viewer" || role == "finance_maker" || role == "finance_reviewer" || role == "finance_poster"
}
func supplyRole(role string) bool {
	return role == "supply_maker" || role == "supply_reviewer" || role == "ipsrs_technician" || role == "ipsrs_reviewer"
}
func workforceRole(role string) bool {
	return role == "hr_maker" || role == "hr_reviewer" || role == "payroll_maker" || role == "payroll_reviewer"
}

func roleRequiresMFA(role string) bool {
	return financeRole(role) || supplyRole(role) || workforceRole(role) || role == "admin" || role == "billing_viewer" || role == "billing_return_maker" || role == "billing_return_reviewer" || role == "billing_cashier" || role == "billing_shift_reviewer" || role == "billing_invoice_officer" || role == "billing_invoice_void_reviewer"
}
func (s *Service) requiresMFA(role string) bool {
	return financeRole(role) || workforceRole(role) || (s.cfg.RequireAdminMFA && roleRequiresMFA(role))
}

// Hospital roles may inherit a viewer, clinician or admin base. Resolve the
// account's actual grants before applying the same policy at login and on use.
func (s *Service) requiresPrincipalMFA(p Principal) bool {
	if workforceRole(p.Role) {
		return true
	}
	if p.localDemoPasswordOnly && s.localDemoAccount(p.Email) {
		return false
	}
	if s.requiresMFA(p.Role) {
		return true
	}
	if p.RoleCode == "admin" || (p.RoleCode == "" && p.Role == "admin") {
		return false // only the built-in admin follows the local admin switch
	}
	for _, grant := range p.Permissions {
		if strings.HasPrefix(grant, "finance.") || (s.cfg.RequireAdminMFA && (strings.HasPrefix(grant, "billing.") || strings.HasPrefix(grant, "supply.procurement.") || strings.HasPrefix(grant, "supply.equipment."))) {
			return true
		}
	}
	return false
}
func permissions(role string) []string {
	switch role {
	case "admin":
		return []string{"identity.users.read", "identity.users.write", "audit.read", "break_glass.review", "scope.read", "files.read", "files.write", "integrations.read", "integrations.manage", "master.read", "master.write", "catalog.read", "catalog.write", "catalog.review", "pharmacy.read", "pharmacy.write", "pharmacy.review", "people.read", "people.write", "people.review", "clinical.privilege.check", "governance.read", "governance.write", "governance.review", "quality.report", "quality.read", "quality.manage", "mpi.read", "mpi.write", "mpi.review", "mpi.merge", "mpi.recover", "revenue.read", "revenue.write", "revenue.review", "revenue.quote", "revenue.charge.test", "revenue.charge.reverse", "finance.read", "finance.write", "finance.review", "finance.account.retire", "frontdesk.read", "frontdesk.schedule.write", "frontdesk.write", "frontdesk.queue", "frontdesk.display", "frontdesk.report", "emr.read", "emr.write", "emr.finalize", "emr.consent", "emr.export", "emr.order", "emr.critical.ack", "supply.read", "supply.write", "supply.review", "supply.procurement.read", "supply.procurement.write", "supply.procurement.review", "supply.equipment.read", "supply.equipment.write", "supply.equipment.review", "diagnostics.read", "diagnostics.write", "diagnostics.review", "pharmacy.dispensing.read", "pharmacy.dispensing.write", "pharmacy.dispensing.review", "billing.read", "billing.write", "billing.review", "billing.procedure.charge", "claims.read", "claims.write", "claims.review", "pilot.read", "pilot.write", "pilot.review", "episodes.read", "episodes.write", "episodes.clinical", "episodes.review", "adt.read", "adt.write", "adt.review", "care.read", "care.write", "care.assign", "care.mar.write", "care.mar.review"}
	case "hr_maker":
		return []string{"people.attendance.read", "people.attendance.write"}
	case "hr_reviewer":
		return []string{"people.attendance.read", "people.attendance.review"}
	case "payroll_maker":
		return []string{"people.attendance.read", "people.payroll.read", "people.payroll.write"}
	case "payroll_reviewer":
		return []string{"people.attendance.read", "people.payroll.read", "people.payroll.review"}
	case "ipsrs_technician":
		return []string{"supply.read", "supply.equipment.read", "supply.equipment.write"}
	case "ipsrs_reviewer":
		return []string{"supply.read", "supply.equipment.read", "supply.equipment.review"}
	case "supply_maker":
		return []string{"supply.read", "supply.write", "supply.procurement.read", "supply.procurement.write"}
	case "supply_reviewer":
		return []string{"supply.read", "supply.review", "supply.procurement.read", "supply.procurement.review"}
	case "finance_viewer":
		return []string{"finance.read"}
	case "finance_maker":
		return []string{"finance.read", "finance.write"}
	case "finance_reviewer":
		return []string{"finance.read", "finance.review", "finance.account.retire"}
	case "finance_poster":
		return []string{"finance.read", "finance.post", "finance.reverse"}
	case "billing_viewer":
		return []string{"billing.read"}
	case "billing_return_maker":
		return []string{"billing.read", "billing.return_credit.write"}
	case "billing_return_reviewer":
		return []string{"billing.read", "billing.return_credit.review"}
	case "billing_cashier":
		return []string{"billing.read", "billing.cashier.write"}
	case "billing_shift_reviewer":
		return []string{"billing.read", "billing.shift.review"}
	case "billing_invoice_officer":
		return []string{"billing.read", "billing.invoice.write", "billing.invoice_void.write", "billing.procedure.charge"}
	case "billing_invoice_void_reviewer":
		return []string{"billing.read", "billing.invoice_void.review"}
	case "clinician":
		return []string{"scope.read", "records.read", "files.read", "files.write", "break_glass.request", "master.read", "catalog.read", "pharmacy.read", "clinical.privilege.check", "governance.read", "quality.report", "quality.read", "emr.read", "emr.write", "emr.finalize", "emr.consent", "emr.export", "emr.order", "emr.critical.ack", "episodes.read", "episodes.clinical", "care.read", "care.write", "care.mar.write", "care.mar.review"}
	default:
		return []string{"scope.read"}
	}
}
func (p Principal) HasPermission(permission string) bool { return hasPermission(p, permission) }

func hasPermission(p Principal, permission string) bool {
	grants := p.Permissions
	if grants == nil {
		grants = permissions(p.Role)
	}
	for _, v := range grants {
		if v == permission {
			return true
		}
	}
	return false
}

func (s *Service) Bootstrap(ctx context.Context, email, password, name, facilityID, unitID string) error {
	email, err := normalizedEmail(email)
	if err != nil {
		return err
	}
	if !validID(facilityID) || !validID(unitID) {
		return errors.New("bootstrap facility and unit must be UUIDs")
	}
	if len(strings.TrimSpace(name)) < 2 || len(name) > 120 {
		return errors.New("bootstrap name must be 2 to 120 characters")
	}
	ph, err := passwordHash(password)
	if err != nil {
		return err
	}
	id, err := audit.NewID()
	if err != nil {
		return err
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(76412983)").Error; err != nil {
			return err
		}
		var count int64
		if err := tx.Model(&User{}).Count(&count).Error; err != nil {
			return err
		}
		if count != 0 {
			return errors.New("bootstrap is only available for an empty identity database")
		}
		u := User{ID: id, Email: email, Name: strings.TrimSpace(name), Role: "admin", FacilityID: facilityID, UnitID: unitID, Active: true, PasswordHash: ph, MFALastStep: -1, RecoveryHashes: json.RawMessage(`[]`)}
		if err := tx.Create(&u).Error; err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Event{ActorID: &id, FacilityID: &facilityID, Action: "identity.bootstrap", ObjectType: "user", ObjectID: id, Outcome: "success"})
	})
}

var errCredentials = errors.New("invalid credentials")
var errRateLimit = errors.New("too many login attempts")

const (
	// ipFailureLimit counts only failed sign-ins: staff behind one NAT address
	// or proxy must not lock each other out by signing in successfully.
	ipFailureLimit = 30
	// accountAttemptLimit counts every attempt on one account.
	accountAttemptLimit = 10
)

func (s *Service) limitBucket(key string) string {
	mac := hmac.New(sha256.New, s.cfg.EncryptionKey)
	_, _ = mac.Write([]byte("rate:" + key))
	return hex.EncodeToString(mac.Sum(nil))
}

// limitReached reports whether a bucket already holds max attempts in the
// current window, without recording a new attempt.
func (s *Service) limitReached(ctx context.Context, key string, max int) error {
	var attempts []int
	err := s.db.WithContext(ctx).Raw(`SELECT attempts FROM iam.login_limits WHERE bucket_key = ? AND window_start >= ?`,
		s.limitBucket(key), s.now().Add(-15*time.Minute)).Scan(&attempts).Error
	if err != nil {
		return err
	}
	if len(attempts) > 0 && attempts[0] >= max {
		return errRateLimit
	}
	return nil
}

func (s *Service) consumeLimit(ctx context.Context, key string, max int) error {
	bucket := s.limitBucket(key)
	now := s.now()
	window := now.Add(-15 * time.Minute)
	var attempts int
	err := s.db.WithContext(ctx).Raw(`INSERT INTO iam.login_limits(bucket_key,window_start,attempts) VALUES (?, ?, 1)
ON CONFLICT(bucket_key) DO UPDATE SET attempts=CASE WHEN iam.login_limits.window_start < ? THEN 1 ELSE iam.login_limits.attempts+1 END,
window_start=CASE WHEN iam.login_limits.window_start < ? THEN EXCLUDED.window_start ELSE iam.login_limits.window_start END RETURNING attempts`, bucket, now, window, window).Scan(&attempts).Error
	if err != nil {
		return err
	}
	if attempts > max {
		return errRateLimit
	}
	return nil
}

func (s *Service) localDemoAccount(email string) bool {
	return s.cfg.Environment == "development" && s.cfg.LocalDemoPasswordOnly &&
		strings.HasSuffix(strings.ToLower(email), "@aluraya.local")
}

// A demo cookie has a separate lookup key. A normal deployment cannot find
// these sessions even if it reuses a development database.
func demoSessionHash(token string) string { return hash("local-demo:" + token) }

func (s *Service) login(ctx context.Context, email, password, code, recovery, ip, requestID string, verifyMFA bool) (User, session, string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if err := s.limitReached(ctx, "ip:"+ip, ipFailureLimit); err != nil {
		return User{}, session{}, "", err
	}
	if err := s.consumeLimit(ctx, "account:"+email, accountAttemptLimit); err != nil {
		return User{}, session{}, "", err
	}
	u, sess, token, err := s.verifyLogin(ctx, email, password, code, recovery, requestID, verifyMFA)
	if errors.Is(err, errCredentials) {
		// Record the failure against the address. Reaching the limit here
		// only affects the next attempt; this one already failed.
		if e := s.consumeLimit(ctx, "ip:"+ip, ipFailureLimit); e != nil && !errors.Is(e, errRateLimit) {
			return User{}, session{}, "", e
		}
	}
	return u, sess, token, err
}

func (s *Service) verifyLogin(ctx context.Context, email, password, code, recovery, requestID string, verifyMFA bool) (User, session, string, error) {
	var u User
	var sess session
	err := s.db.WithContext(ctx).Where("lower(email) = ?", email).First(&u).Error
	ph := s.dummyHash
	if err == nil {
		ph = u.PasswordHash
	}
	passErr := bcrypt.CompareHashAndPassword([]byte(ph), []byte(password))
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return u, sess, "", err
	}
	if err != nil || passErr != nil || !u.Active {
		if e := audit.Record(ctx, s.db, audit.Event{Action: "identity.login", ObjectType: "session", Outcome: "denied", RequestID: requestID}); e != nil {
			return u, sess, "", e
		}
		return User{}, sess, "", errCredentials
	}
	token, err := randomToken()
	if err != nil {
		return u, sess, "", err
	}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&u, "id = ?", u.ID).Error; err != nil {
			return err
		}
		if !u.Active || u.PasswordHash != ph {
			return errCredentials
		}
		p, err := s.resolve(ctx, tx, u, sess, token)
		if err != nil {
			return err
		}
		demo := !workforceRole(p.Role) && s.localDemoAccount(u.Email) && !verifyMFA && code == "" && recovery == ""
		tokenHash := hash(token)
		action := "identity.login"
		mfaOK := !s.requiresPrincipalMFA(p)
		if demo {
			tokenHash = demoSessionHash(token)
			action = "identity.login.local_demo"
			mfaOK = false
		} else if u.MFASecret != "" {
			secret, err := s.decrypt(u.MFASecret)
			if err != nil {
				return err
			}
			step, valid := validTOTP(secret, code, s.now(), u.MFALastStep)
			if valid {
				if err := tx.Model(&u).Update("mfa_last_step", step).Error; err != nil {
					return err
				}
			} else {
				var hashes []string
				if err := json.Unmarshal(u.RecoveryHashes, &hashes); err != nil {
					return err
				}
				found := -1
				if recovery != "" {
					h := hash(normalizeRecovery(recovery))
					for i, v := range hashes {
						if hmac.Equal([]byte(h), []byte(v)) {
							found = i
						}
					}
				}
				if found < 0 {
					return errCredentials
				}
				hashes = append(hashes[:found], hashes[found+1:]...)
				data, _ := json.Marshal(hashes)
				if err := tx.Model(&u).Update("recovery_hashes", json.RawMessage(data)).Error; err != nil {
					return err
				}
			}
			mfaOK = true
		}
		sess = session{TokenHash: tokenHash, UserID: u.ID, MFAAuthenticated: mfaOK, ExpiresAt: s.now().Add(s.cfg.SessionTTL), CreatedAt: s.now()}
		if err := tx.Create(&sess).Error; err != nil {
			return err
		}
		return s.event(ctx, tx, principal(u, sess, token), action, "session", "", "success", requestID)
	})
	if errors.Is(err, errCredentials) {
		if e := audit.Record(ctx, s.db, audit.Event{Action: "identity.login", ObjectType: "session", Outcome: "denied", RequestID: requestID}); e != nil {
			return User{}, session{}, "", e
		}
	}
	return u, sess, token, err
}

func (s *Service) authenticate(ctx context.Context, token string) (Principal, error) {
	if len(token) != 43 {
		return Principal{}, errCredentials
	}
	var sess session
	keys := []string{hash(token)}
	if s.cfg.LocalDemoPasswordOnly && s.cfg.Environment == "development" {
		keys = append(keys, demoSessionHash(token))
	}
	if err := s.db.WithContext(ctx).Where("token_hash IN ? AND expires_at > ?", keys, s.now()).First(&sess).Error; err != nil {
		return Principal{}, err
	}
	var u User
	if err := s.db.WithContext(ctx).First(&u, "id = ? AND active = true", sess.UserID).Error; err != nil {
		return Principal{}, err
	}
	return s.resolve(ctx, s.db, u, sess, token)
}

func (s *Service) event(ctx context.Context, tx *gorm.DB, p Principal, action, objectType, objectID, outcome, requestID string) error {
	return audit.Record(ctx, tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: action, ObjectType: objectType, ObjectID: objectID, Outcome: outcome, RequestID: requestID})
}

// AuthorizeScope checks only application role/scope. It does not grant clinical
// privilege, assert a patient belongs to a unit, or replace future MPI resolution.
func (s *Service) AuthorizeScope(ctx context.Context, p Principal, permission, facilityID, unitID, patientID string) (bool, error) {
	if !hasPermission(p, permission) || facilityID != p.FacilityID {
		return false, nil
	}
	if p.Role == "admin" && permission != "records.read" {
		return true, nil
	}
	if unitID == p.UnitID {
		return true, nil
	}
	if permission != "records.read" || !validID(patientID) || !validID(unitID) {
		return false, nil
	}
	var n int64
	err := s.db.WithContext(ctx).Model(&Grant{}).Where("user_id = ? AND facility_id = ? AND unit_id = ? AND patient_id = ? AND expires_at > ? AND revoked_at IS NULL", p.ID, p.FacilityID, unitID, patientID, s.now()).Count(&n).Error
	return n > 0, err
}

func (s *Service) String() string {
	return fmt.Sprintf("identity(service, environment=%s)", s.cfg.Environment)
}
