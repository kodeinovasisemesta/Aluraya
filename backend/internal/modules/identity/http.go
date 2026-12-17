package identity

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"

	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const cookieName = "aluraya_session"

func (s *Service) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/auth/login-policy", func(w http.ResponseWriter, r *http.Request) {
		private(w)
		respond(w, http.StatusOK, map[string]bool{"local_demo_password_only": s.cfg.Environment == "development" && s.cfg.LocalDemoPasswordOnly})
	})
	mux.HandleFunc("POST /api/v1/auth/login", s.handleLogin)
	mux.Handle("GET /api/v1/auth/me", s.wrap("", true, http.HandlerFunc(s.handleMe)))
	mux.Handle("POST /api/v1/auth/logout", s.wrap("", true, http.HandlerFunc(s.handleLogout)))
	mux.Handle("POST /api/v1/auth/mfa/setup", s.wrap("", true, http.HandlerFunc(s.handleMFASetup)))
	mux.Handle("POST /api/v1/auth/mfa/confirm", s.wrap("", true, http.HandlerFunc(s.handleMFAConfirm)))
	mux.Handle("GET /api/v1/admin/users", s.Require("identity.users.read")(http.HandlerFunc(s.handleUsers)))
	mux.Handle("POST /api/v1/admin/users", s.Require("identity.users.write")(http.HandlerFunc(s.handleCreateUser)))
	mux.Handle("PATCH /api/v1/admin/users/{id}", s.Require("identity.users.write")(http.HandlerFunc(s.handlePatchUser)))
	mux.Handle("GET /api/v1/admin/roles", s.Require("identity.users.read")(http.HandlerFunc(s.handleRoles)))
	mux.Handle("POST /api/v1/admin/roles", s.Require("identity.users.write")(http.HandlerFunc(s.handleCreateRole)))
	mux.Handle("PATCH /api/v1/admin/roles/{code}", s.Require("identity.users.write")(http.HandlerFunc(s.handlePatchRole)))
	mux.Handle("GET /api/v1/audit/events", s.Require("audit.read")(http.HandlerFunc(s.handleAudit)))
	mux.Handle("GET /api/v1/break-glass", s.Require("scope.read")(http.HandlerFunc(s.handleGrants)))
	mux.Handle("POST /api/v1/break-glass", s.Require("break_glass.request")(http.HandlerFunc(s.handleCreateGrant)))
	mux.Handle("POST /api/v1/break-glass/{id}/review", s.Require("break_glass.review")(http.HandlerFunc(s.handleReviewGrant)))
	mux.Handle("GET /api/v1/access/check", s.Require("scope.read")(http.HandlerFunc(s.handleAccess)))
}

// Require authenticates a session, enforces MFA and action permission, records
// the access, and validates Origin/CSRF before forwarding mutating requests.
func (s *Service) Require(permission string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler { return s.wrap(permission, false, next) }
}

func (s *Service) wrap(permission string, allowMFASetup bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		private(w)
		cookie, err := r.Cookie(cookieName)
		if err != nil {
			failure(w, r, 401, "UNAUTHENTICATED", "Silakan masuk terlebih dahulu.")
			return
		}
		p, err := s.authenticate(r.Context(), cookie.Value)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) || errors.Is(err, errCredentials) {
				failure(w, r, 401, "UNAUTHENTICATED", "Sesi tidak berlaku.")
			} else {
				failure(w, r, 503, "IDENTITY_UNAVAILABLE", "Layanan identitas belum tersedia.")
			}
			return
		}
		if p.localDemoPasswordOnly && strings.HasPrefix(r.URL.Path, "/api/v1/auth/mfa/") {
			failure(w, r, 403, "MFA_REQUIRED", "Masuk dengan verifikasi untuk mengatur autentikator.")
			return
		}
		if !allowMFASetup && s.requiresPrincipalMFA(p) && !p.MFAAuthenticated {
			failure(w, r, 403, "MFA_REQUIRED", "Aktifkan autentikasi dua faktor terlebih dahulu.")
			return
		}
		if permission != "" && !hasPermission(p, permission) {
			_ = s.event(r.Context(), s.db, p, "access.denied", "endpoint", r.URL.Path, "denied", httpserver.RequestID(r.Context()))
			failure(w, r, 403, "FORBIDDEN", "Akses tidak diizinkan.")
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" {
			if !s.originAllowed(r) {
				failure(w, r, 403, "ORIGIN_REJECTED", "Origin permintaan tidak diizinkan.")
				return
			}
			expected := s.csrf(cookie.Value)
			if subtle.ConstantTimeCompare([]byte(expected), []byte(r.Header.Get("X-CSRF-Token"))) != 1 {
				failure(w, r, 403, "CSRF_REJECTED", "Token permintaan tidak berlaku.")
				return
			}
		}
		if err := s.event(r.Context(), s.db, p, "access.authorized", "endpoint", r.URL.Path, "success", httpserver.RequestID(r.Context())); err != nil {
			failure(w, r, 503, "AUDIT_UNAVAILABLE", "Pencatatan akses belum tersedia.")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalKey{}, p)))
	})
}

func (s *Service) originAllowed(r *http.Request) bool {
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		return false
	}
	for _, origin := range s.cfg.TrustedOrigins {
		if origin == r.Header.Get("Origin") {
			return true
		}
	}
	return false
}

func private(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
}
func respond(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func failure(w http.ResponseWriter, r *http.Request, status int, code, message string) {
	private(w)
	respond(w, status, map[string]any{"error": map[string]any{"code": code, "message": message, "request_id": httpserver.RequestID(r.Context())}})
}
func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		failure(w, r, 415, "JSON_REQUIRED", "Gunakan Content-Type application/json.")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		failure(w, r, 400, "INVALID_JSON", "Isi permintaan tidak valid.")
		return false
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		failure(w, r, 400, "INVALID_JSON", "Isi permintaan tidak valid.")
		return false
	}
	return true
}

func (s *Service) mePayload(p Principal) map[string]any {
	perms := p.Permissions
	if perms == nil {
		perms = permissions(p.Role)
	}
	code := p.RoleCode
	if code == "" {
		code = p.Role
	}
	payload := map[string]any{"user": userView{p.ID, p.Email, p.Name, code, p.FacilityID, p.UnitID, true, p.MFAEnabled, p.RoleName, nil}, "permissions": perms, "csrf_token": s.csrf(p.token), "mfa_setup_required": s.requiresPrincipalMFA(p) && !p.MFAAuthenticated}
	if p.localDemoPasswordOnly {
		payload["local_demo_password_only"] = true
	}
	return payload
}
func (s *Service) handleLogin(w http.ResponseWriter, r *http.Request) {
	private(w)
	if !s.originAllowed(r) {
		failure(w, r, 403, "ORIGIN_REJECTED", "Origin permintaan tidak diizinkan.")
		return
	}
	var body struct {
		Email        string `json:"email"`
		Password     string `json:"password"`
		MFACode      string `json:"mfa_code"`
		RecoveryCode string `json:"recovery_code"`
		VerifyMFA    bool   `json:"verify_mfa"`
	}
	if !decode(w, r, &body) {
		return
	}
	if len(body.Email) > 254 || len(body.Password) > 72 || len(body.MFACode) > 6 || len(body.RecoveryCode) > 64 {
		failure(w, r, 401, "INVALID_CREDENTIALS", "Email, kata sandi, atau kode verifikasi tidak sesuai.")
		return
	}
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		ip = r.RemoteAddr
	}
	u, sess, token, err := s.login(r.Context(), body.Email, body.Password, body.MFACode, body.RecoveryCode, ip, httpserver.RequestID(r.Context()), body.VerifyMFA)
	if err != nil {
		switch {
		case errors.Is(err, errRateLimit):
			w.Header().Set("Retry-After", "900")
			failure(w, r, 429, "RATE_LIMITED", "Terlalu banyak percobaan. Coba lagi nanti.")
		case errors.Is(err, errCredentials):
			failure(w, r, 401, "INVALID_CREDENTIALS", "Email, kata sandi, atau kode verifikasi tidak sesuai.")
		default:
			failure(w, r, 503, "IDENTITY_UNAVAILABLE", "Layanan identitas belum tersedia.")
		}
		return
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: token, Path: "/", HttpOnly: true, Secure: s.cfg.Environment == "production", SameSite: http.SameSiteStrictMode, Expires: sess.ExpiresAt, MaxAge: int(s.cfg.SessionTTL.Seconds())})
	p, err := s.resolve(r.Context(), s.db, u, sess, token)
	if err != nil {
		failure(w, r, 503, "IDENTITY_UNAVAILABLE", "Layanan identitas belum tersedia.")
		return
	}
	respond(w, 200, s.mePayload(p))
}
func (s *Service) handleMe(w http.ResponseWriter, r *http.Request) {
	p, _ := PrincipalFromContext(r.Context())
	respond(w, 200, s.mePayload(p))
}
func (s *Service) handleLogout(w http.ResponseWriter, r *http.Request) {
	p, _ := PrincipalFromContext(r.Context())
	err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("token_hash = ?", p.sessionHash).Delete(&session{}).Error; err != nil {
			return err
		}
		return s.event(r.Context(), tx, p, "identity.logout", "session", "", "success", httpserver.RequestID(r.Context()))
	})
	if err != nil {
		failure(w, r, 503, "LOGOUT_FAILED", "Sesi belum dapat dicabut.")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", HttpOnly: true, Secure: s.cfg.Environment == "production", SameSite: http.SameSiteStrictMode, MaxAge: -1})
	respond(w, 200, map[string]bool{"logged_out": true})
}

func (s *Service) handleMFASetup(w http.ResponseWriter, r *http.Request) {
	p, _ := PrincipalFromContext(r.Context())
	var body struct{}
	if !decode(w, r, &body) {
		return
	}
	secret, uri, err := newTOTP(p.Email)
	if err != nil {
		failure(w, r, 503, "MFA_UNAVAILABLE", "MFA belum tersedia.")
		return
	}
	encrypted, err := s.encrypt(secret)
	if err != nil {
		failure(w, r, 503, "MFA_UNAVAILABLE", "MFA belum tersedia.")
		return
	}
	err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var u User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&u, "id = ?", p.ID).Error; err != nil {
			return err
		}
		if u.MFASecret != "" {
			return errAlreadyEnrolled
		}
		if err := tx.Model(&u).Update("mfa_pending_secret", encrypted).Error; err != nil {
			return err
		}
		return s.event(r.Context(), tx, p, "identity.mfa.setup", "user", p.ID, "success", httpserver.RequestID(r.Context()))
	})
	if errors.Is(err, errAlreadyEnrolled) {
		failure(w, r, 409, "MFA_ALREADY_ENABLED", "MFA sudah aktif.")
		return
	}
	if err != nil {
		failure(w, r, 503, "MFA_UNAVAILABLE", "MFA belum tersedia.")
		return
	}
	respond(w, 200, map[string]string{"secret": secret, "otpauth_uri": uri})
}

var errAlreadyEnrolled = errors.New("MFA already enrolled")

func (s *Service) handleMFAConfirm(w http.ResponseWriter, r *http.Request) {
	p, _ := PrincipalFromContext(r.Context())
	var body struct {
		Code string `json:"code"`
	}
	if !decode(w, r, &body) {
		return
	}
	plain, hashes, err := recoveryCodes()
	if err != nil {
		failure(w, r, 503, "MFA_UNAVAILABLE", "MFA belum tersedia.")
		return
	}
	err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var u User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&u, "id = ?", p.ID).Error; err != nil {
			return err
		}
		if u.MFASecret != "" {
			return errAlreadyEnrolled
		}
		if u.MFAPendingSecret == "" {
			return errCredentials
		}
		secret, err := s.decrypt(u.MFAPendingSecret)
		if err != nil {
			return err
		}
		step, valid := validTOTP(secret, body.Code, s.now(), -1)
		if !valid {
			return errCredentials
		}
		data, _ := json.Marshal(hashes)
		if err := tx.Model(&u).Updates(map[string]any{"mfa_secret": u.MFAPendingSecret, "mfa_pending_secret": "", "mfa_last_step": step, "recovery_hashes": json.RawMessage(data)}).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ? AND token_hash <> ?", p.ID, p.sessionHash).Delete(&session{}).Error; err != nil {
			return err
		}
		if err := tx.Model(&session{}).Where("token_hash = ?", p.sessionHash).Update("mfa_authenticated", true).Error; err != nil {
			return err
		}
		return s.event(r.Context(), tx, p, "identity.mfa.confirm", "user", p.ID, "success", httpserver.RequestID(r.Context()))
	})
	if errors.Is(err, errCredentials) {
		failure(w, r, 422, "INVALID_MFA_CODE", "Kode autentikator tidak sesuai.")
		return
	}
	if errors.Is(err, errAlreadyEnrolled) {
		failure(w, r, 409, "MFA_ALREADY_ENABLED", "MFA sudah aktif.")
		return
	}
	if err != nil {
		failure(w, r, 503, "MFA_UNAVAILABLE", "MFA belum tersedia.")
		return
	}
	respond(w, 200, map[string]any{"recovery_codes": plain})
}

func (s *Service) handleUsers(w http.ResponseWriter, r *http.Request) {
	p, _ := PrincipalFromContext(r.Context())
	var users []User
	if err := s.db.WithContext(r.Context()).Where("facility_id = ?", p.FacilityID).Order("created_at,id").Limit(200).Find(&users).Error; err != nil {
		failure(w, r, 503, "USERS_UNAVAILABLE", "Data pengguna belum tersedia.")
		return
	}
	views := make([]userView, 0, len(users))
	for _, u := range users {
		views = append(views, publicUser(u))
	}
	respond(w, 200, map[string]any{"users": views})
}
func (s *Service) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	p, _ := PrincipalFromContext(r.Context())
	var body struct {
		Email      string `json:"email"`
		Name       string `json:"name"`
		Password   string `json:"password"`
		Role       string `json:"role"`
		FacilityID string `json:"facility_id"`
		UnitID     string `json:"unit_id"`
		// Permissions: omit/null = follow the role; an array = only these menus.
		Permissions *[]string `json:"permissions"`
	}
	if !decode(w, r, &body) {
		return
	}
	email, err := normalizedEmail(body.Email)
	own, permErr := s.accountPermissions(r.Context(), s.db, body.Role, body.Permissions)
	if err != nil || len(strings.TrimSpace(body.Name)) < 2 || len(body.Name) > 120 || permErr != nil || !validID(body.UnitID) {
		failure(w, r, 422, "INVALID_USER", "Email, nama, role, dan UUID unit wajib valid.")
		return
	}
	if body.FacilityID != "" && body.FacilityID != p.FacilityID {
		failure(w, r, 403, "FACILITY_SCOPE_REJECTED", "Fasilitas berada di luar scope Anda.")
		return
	}
	ph, err := passwordHash(body.Password)
	if err != nil {
		failure(w, r, 422, "INVALID_PASSWORD", "Kata sandi harus 14 sampai 72 byte.")
		return
	}
	id, err := audit.NewID()
	if err != nil {
		failure(w, r, 503, "USER_CREATE_FAILED", "Pengguna belum dapat dibuat.")
		return
	}
	u := User{ID: id, Email: email, Name: strings.TrimSpace(body.Name), PasswordHash: ph, Role: body.Role, FacilityID: p.FacilityID, UnitID: body.UnitID, Active: true, MFALastStep: -1, RecoveryHashes: json.RawMessage(`[]`), Permissions: own}
	err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&u).Error; err != nil {
			return err
		}
		return s.event(r.Context(), tx, p, "identity.user.create", "user", id, "success", httpserver.RequestID(r.Context()))
	})
	if err != nil {
		failure(w, r, 409, "USER_CREATE_FAILED", "Email mungkin sudah digunakan atau data pengguna belum dapat disimpan.")
		return
	}
	respond(w, 201, map[string]any{"user": publicUser(u)})
}

func (s *Service) handlePatchUser(w http.ResponseWriter, r *http.Request) {
	p, _ := PrincipalFromContext(r.Context())
	id := r.PathValue("id")
	if !validID(id) {
		failure(w, r, 400, "INVALID_ID", "ID pengguna tidak valid.")
		return
	}
	var body struct {
		Name   *string `json:"name"`
		Role   *string `json:"role"`
		Active *bool   `json:"active"`
		UnitID *string `json:"unit_id"`
		// Permissions: absent = unchanged, null = follow the role, array = only these.
		Permissions json.RawMessage `json:"permissions"`
	}
	if !decode(w, r, &body) {
		return
	}
	updates := map[string]any{}
	permsChanged := len(body.Permissions) > 0
	if body.Name != nil {
		if len(strings.TrimSpace(*body.Name)) < 2 || len(*body.Name) > 120 {
			failure(w, r, 422, "INVALID_NAME", "Nama tidak valid.")
			return
		}
		updates["name"] = strings.TrimSpace(*body.Name)
	}
	if body.Role != nil {
		updates["role"] = *body.Role
	}
	if body.Active != nil {
		updates["active"] = *body.Active
	}
	if body.UnitID != nil {
		if !validID(*body.UnitID) {
			failure(w, r, 422, "INVALID_UNIT", "Unit harus UUID.")
			return
		}
		updates["unit_id"] = *body.UnitID
	}
	if len(updates) == 0 {
		failure(w, r, 422, "EMPTY_UPDATE", "Pilih perubahan pengguna.")
		return
	}
	if permsChanged {
		updates["permissions"] = nil
	}
	if id == p.ID && (body.Role != nil || body.Active != nil || body.UnitID != nil || permsChanged) {
		failure(w, r, 409, "SELF_ACCESS_CHANGE_REJECTED", "Perubahan akses sendiri memerlukan admin lain.")
		return
	}
	var u User
	err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(76412984)").Error; err != nil {
			return err
		}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&u, "id = ? AND facility_id = ?", id, p.FacilityID).Error; err != nil {
			return err
		}
		if body.Role != nil || permsChanged {
			role := u.Role
			if body.Role != nil {
				role = *body.Role
			}
			var requested *[]string
			if permsChanged && string(body.Permissions) != "null" {
				var list []string
				if err := json.Unmarshal(body.Permissions, &list); err != nil {
					return errInvalidAccess
				}
				requested = &list
			}
			own, err := s.accountPermissions(r.Context(), tx, role, requested)
			if err != nil {
				return errInvalidAccess
			}
			if own != nil {
				updates["permissions"] = own
			} else {
				updates["permissions"] = gorm.Expr("NULL")
			}
		}
		if u.Role == "admin" && u.Active && ((body.Role != nil && *body.Role != "admin") || (body.Active != nil && !*body.Active)) {
			var count int64
			if err := tx.Model(&User{}).Where("facility_id = ? AND role = 'admin' AND active = true", p.FacilityID).Count(&count).Error; err != nil {
				return err
			}
			if count <= 1 {
				return errLastAdmin
			}
		}
		if err := tx.Model(&u).Updates(updates).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", id).Delete(&session{}).Error; err != nil {
			return err
		}
		if err := tx.First(&u, "id = ?", id).Error; err != nil {
			return err
		}
		return s.event(r.Context(), tx, p, "identity.user.update", "user", id, "success", httpserver.RequestID(r.Context()))
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		failure(w, r, 404, "USER_NOT_FOUND", "Pengguna tidak ditemukan.")
		return
	}
	if errors.Is(err, errInvalidAccess) {
		failure(w, r, 422, "INVALID_ROLE", "Role tidak aktif/dikenal atau menu yang dipilih di luar hak role tersebut.")
		return
	}
	if errors.Is(err, errLastAdmin) {
		failure(w, r, 409, "LAST_ADMIN", "Admin aktif terakhir tidak dapat dinonaktifkan.")
		return
	}
	if err != nil {
		failure(w, r, 503, "USER_UPDATE_FAILED", "Pengguna belum dapat diperbarui.")
		return
	}
	respond(w, 200, map[string]any{"user": publicUser(u)})
}

var errLastAdmin = errors.New("last administrator")
var errInvalidAccess = errors.New("invalid role or permissions")

func (s *Service) handleAudit(w http.ResponseWriter, r *http.Request) {
	p, _ := PrincipalFromContext(r.Context())
	var events []audit.Event
	if err := s.db.WithContext(r.Context()).Where("facility_id = ? OR facility_id IS NULL", p.FacilityID).Order("occurred_at DESC,id").Limit(100).Find(&events).Error; err != nil {
		failure(w, r, 503, "AUDIT_UNAVAILABLE", "Audit belum tersedia.")
		return
	}
	if events == nil {
		events = []audit.Event{}
	}
	respond(w, 200, map[string]any{"events": events})
}

func (s *Service) handleAccess(w http.ResponseWriter, r *http.Request) {
	p, _ := PrincipalFromContext(r.Context())
	unit := r.URL.Query().Get("unit_id")
	facility := r.URL.Query().Get("facility_id")
	patient := r.URL.Query().Get("patient_id")
	action := r.URL.Query().Get("action")
	if facility == "" {
		facility = p.FacilityID
	}
	if unit == "" {
		unit = p.UnitID
	}
	if action == "" {
		action = "records.read"
	}
	if !validID(unit) || !validID(facility) || (patient != "" && !validID(patient)) {
		failure(w, r, 422, "INVALID_SCOPE", "Scope harus memakai UUID yang valid.")
		return
	}
	allowed, err := s.AuthorizeScope(r.Context(), p, action, facility, unit, patient)
	if err != nil {
		failure(w, r, 503, "ACCESS_UNAVAILABLE", "Pemeriksaan akses belum tersedia.")
		return
	}
	source := "denied"
	if allowed {
		source = "role_unit"
		if p.Role != "admin" && unit != p.UnitID {
			source = "break_glass"
		}
	}
	respond(w, 200, map[string]any{"allowed": allowed, "source": source, "clinical_privilege_verified": false, "note": "Pemeriksaan scope platform; belum merupakan izin pelayanan atau validasi relasi pasien MPI."})
}
