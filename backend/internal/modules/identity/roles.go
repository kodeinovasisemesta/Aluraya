package identity

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Role is a configurable hospital role. System roles keep the permissions defined
// in code (permissions()); other roles store theirs in the row.
type Role struct {
	Code        string          `json:"code" gorm:"primaryKey"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	BaseRole    string          `json:"base_role"`
	Permissions json.RawMessage `json:"-" gorm:"type:jsonb"`
	System      bool            `json:"system"`
	Active      bool            `json:"active"`
	SortOrder   int             `json:"sort_order"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

func (Role) TableName() string { return "iam.roles" }

type roleView struct {
	Role
	Permissions []string `json:"permissions"`
	Editable    bool     `json:"editable"`
	Users       int64    `json:"users"`
}

var roleCodePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{2,40}$`)

// assignablePermissions are the permissions a superadmin may give to a hospital
// role or account. Account and role management stay with the system admin role.
func assignablePermissions() []string {
	out := []string{}
	seen := map[string]bool{}
	extra := []string{"lab.read", "lab.write", "lab.review", "radiology.read", "radiology.write", "radiology.review", "episodes.triage"}
	for _, p := range append(append(permissions("admin"), permissions("clinician")...), extra...) {
		if strings.HasPrefix(p, "identity.") || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

func assignable(p string) bool {
	for _, v := range assignablePermissions() {
		if v == p {
			return true
		}
	}
	return false
}

// cleanPermissions validates, de-duplicates and sorts a requested permission list.
func cleanPermissions(in []string, allowed func(string) bool) ([]string, bool) {
	seen := map[string]bool{"scope.read": true}
	out := []string{"scope.read"}
	for _, p := range in {
		p = strings.TrimSpace(p)
		if p == "" || seen[p] {
			continue
		}
		if !allowed(p) {
			return nil, false
		}
		seen[p] = true
		out = append(out, p)
	}
	sort.Strings(out)
	return out, true
}

func decodeList(raw json.RawMessage) []string {
	var out []string
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	if json.Unmarshal(raw, &out) != nil {
		return []string{}
	}
	return out
}

func rolePermissionList(r Role) []string {
	if r.System {
		return permissions(r.Code)
	}
	return decodeList(r.Permissions)
}

func (s *Service) loadRole(ctx context.Context, tx *gorm.DB, code string) (Role, error) {
	var r Role
	err := tx.WithContext(ctx).First(&r, "code = ?", code).Error
	return r, err
}

// effectivePermissions = role permissions, narrowed to the account's own menu
// selection when the superadmin set one. Inactive roles keep only scope.read.
func effectivePermissions(r Role, u User) []string {
	base := rolePermissionList(r)
	if !r.Active {
		return []string{"scope.read"}
	}
	own := decodeList(u.Permissions)
	if own == nil {
		return base
	}
	allowed := map[string]bool{}
	for _, p := range own {
		allowed[p] = true
	}
	out := []string{}
	for _, p := range base {
		if allowed[p] || p == "scope.read" {
			out = append(out, p)
		}
	}
	return out
}

// resolve builds the request principal. Principal.Role carries the base role so
// existing actor checks (admin/clinician) keep working for hospital roles;
// RoleCode/RoleName carry the actual assigned role.
func (s *Service) resolve(ctx context.Context, tx *gorm.DB, u User, sess session, token string) (Principal, error) {
	p := principal(u, sess, token)
	if sess.TokenHash == demoSessionHash(token) {
		if !s.localDemoAccount(u.Email) {
			return p, errCredentials
		}
		p.localDemoPasswordOnly = true
		p.MFAAuthenticated = false
	}
	r, err := s.loadRole(ctx, tx, u.Role)
	if err != nil {
		return p, err
	}
	p.RoleCode, p.RoleName, p.Role = r.Code, r.Name, r.BaseRole
	p.Permissions = effectivePermissions(r, u)
	// Sessions created while MFA was optional may carry a true flag even
	// though the account never enrolled. Require enrollment after an upgrade.
	if !p.MFAEnabled && s.requiresPrincipalMFA(p) {
		p.MFAAuthenticated = false
	}
	return p, nil
}

func (s *Service) roleViews(ctx context.Context, facilityID string) ([]roleView, error) {
	var roles []Role
	if err := s.db.WithContext(ctx).Order("sort_order, name").Find(&roles).Error; err != nil {
		return nil, err
	}
	type count struct {
		Role string
		N    int64
	}
	var counts []count
	if err := s.db.WithContext(ctx).Model(&User{}).Select("role, count(*) AS n").Where("facility_id = ?", facilityID).Group("role").Scan(&counts).Error; err != nil {
		return nil, err
	}
	byRole := map[string]int64{}
	for _, c := range counts {
		byRole[c.Role] = c.N
	}
	out := make([]roleView, 0, len(roles))
	for _, r := range roles {
		perms := rolePermissionList(r)
		if perms == nil {
			perms = []string{}
		}
		out = append(out, roleView{Role: r, Permissions: perms, Editable: !r.System, Users: byRole[r.Code]})
	}
	return out, nil
}

func (s *Service) handleRoles(w http.ResponseWriter, r *http.Request) {
	p, _ := PrincipalFromContext(r.Context())
	views, err := s.roleViews(r.Context(), p.FacilityID)
	if err != nil {
		failure(w, r, 503, "ROLES_UNAVAILABLE", "Daftar role belum tersedia.")
		return
	}
	respond(w, 200, map[string]any{"roles": views, "assignable": assignablePermissions()})
}

type roleBody struct {
	Code        *string   `json:"code"`
	Name        *string   `json:"name"`
	Description *string   `json:"description"`
	BaseRole    *string   `json:"base_role"`
	Permissions *[]string `json:"permissions"`
	Active      *bool     `json:"active"`
}

func (s *Service) handleCreateRole(w http.ResponseWriter, r *http.Request) {
	p, _ := PrincipalFromContext(r.Context())
	var body roleBody
	if !decode(w, r, &body) {
		return
	}
	if body.Code == nil || body.Name == nil || body.BaseRole == nil || body.Permissions == nil {
		failure(w, r, 422, "INVALID_ROLE", "Kode, nama, jenis dasar dan hak akses role wajib diisi.")
		return
	}
	code := strings.ToLower(strings.TrimSpace(*body.Code))
	name := strings.TrimSpace(*body.Name)
	desc := ""
	if body.Description != nil {
		desc = strings.TrimSpace(*body.Description)
	}
	base := *body.BaseRole
	perms, ok := cleanPermissions(*body.Permissions, assignable)
	if !roleCodePattern.MatchString(code) || len(name) < 2 || len(name) > 80 || len(desc) > 300 || (base != "admin" && base != "clinician" && base != "viewer") || !ok {
		failure(w, r, 422, "INVALID_ROLE", "Kode role (huruf kecil/angka/_), nama, jenis dasar atau hak akses tidak valid.")
		return
	}
	data, _ := json.Marshal(perms)
	role := Role{Code: code, Name: name, Description: desc, BaseRole: base, Permissions: data, Active: true, SortOrder: 100}
	err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&role).Error; err != nil {
			return err
		}
		return s.event(r.Context(), tx, p, "identity.role.create", "role", code, "success", httpserver.RequestID(r.Context()))
	})
	if err != nil {
		failure(w, r, 409, "ROLE_CREATE_FAILED", "Kode role mungkin sudah dipakai.")
		return
	}
	respond(w, 201, map[string]any{"role": roleView{Role: role, Permissions: perms, Editable: true}})
}

var errSystemRole = errors.New("system role")

func (s *Service) handlePatchRole(w http.ResponseWriter, r *http.Request) {
	p, _ := PrincipalFromContext(r.Context())
	code := r.PathValue("code")
	var body roleBody
	if !decode(w, r, &body) {
		return
	}
	updates := map[string]any{}
	if body.Name != nil {
		n := strings.TrimSpace(*body.Name)
		if len(n) < 2 || len(n) > 80 {
			failure(w, r, 422, "INVALID_ROLE", "Nama role tidak valid.")
			return
		}
		updates["name"] = n
	}
	if body.Description != nil {
		d := strings.TrimSpace(*body.Description)
		if len(d) > 300 {
			failure(w, r, 422, "INVALID_ROLE", "Deskripsi terlalu panjang.")
			return
		}
		updates["description"] = d
	}
	locked := body.Permissions != nil || body.BaseRole != nil || body.Active != nil || body.Code != nil
	if body.Permissions != nil {
		perms, ok := cleanPermissions(*body.Permissions, assignable)
		if !ok {
			failure(w, r, 422, "INVALID_PERMISSION", "Ada hak akses yang tidak dikenal atau tidak boleh diberikan.")
			return
		}
		data, _ := json.Marshal(perms)
		updates["permissions"] = json.RawMessage(data)
	}
	if body.BaseRole != nil {
		if b := *body.BaseRole; b != "admin" && b != "clinician" && b != "viewer" {
			failure(w, r, 422, "INVALID_ROLE", "Jenis dasar role tidak valid.")
			return
		}
		updates["base_role"] = *body.BaseRole
	}
	if body.Active != nil {
		updates["active"] = *body.Active
	}
	if body.Code != nil {
		failure(w, r, 422, "INVALID_ROLE", "Kode role tidak dapat diubah.")
		return
	}
	if len(updates) == 0 {
		failure(w, r, 422, "EMPTY_UPDATE", "Pilih perubahan role.")
		return
	}
	updates["updated_at"] = s.now()
	var role Role
	err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&role, "code = ?", code).Error; err != nil {
			return err
		}
		if role.System && locked {
			return errSystemRole
		}
		if err := tx.Model(&role).Updates(updates).Error; err != nil {
			return err
		}
		if locked {
			// Access changed: end sessions of this role's accounts so the new menus apply.
			if err := tx.Where("user_id IN (SELECT id FROM iam.users WHERE role = ?)", code).Delete(&session{}).Error; err != nil {
				return err
			}
		}
		if err := tx.First(&role, "code = ?", code).Error; err != nil {
			return err
		}
		return s.event(r.Context(), tx, p, "identity.role.update", "role", code, "success", httpserver.RequestID(r.Context()))
	})
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		failure(w, r, 404, "ROLE_NOT_FOUND", "Role tidak ditemukan.")
	case errors.Is(err, errSystemRole):
		failure(w, r, 409, "SYSTEM_ROLE_LOCKED", "Hak akses role bawaan sistem tidak dapat diubah; hanya nama dan deskripsi.")
	case err != nil:
		failure(w, r, 503, "ROLE_UPDATE_FAILED", "Role belum dapat diperbarui.")
	default:
		respond(w, 200, map[string]any{"role": roleView{Role: role, Permissions: rolePermissionList(role), Editable: !role.System}})
	}
}

// accountPermissions validates an account's own menu selection against its role.
// nil means "follow the role".
func (s *Service) accountPermissions(ctx context.Context, tx *gorm.DB, roleCode string, requested *[]string) (json.RawMessage, error) {
	role, err := s.loadRole(ctx, tx, roleCode)
	if err != nil || !role.Active {
		return nil, errors.New("role")
	}
	if requested == nil {
		return nil, nil
	}
	inRole := map[string]bool{}
	for _, p := range rolePermissionList(role) {
		inRole[p] = true
	}
	perms, ok := cleanPermissions(*requested, func(p string) bool { return inRole[p] })
	if !ok {
		return nil, errors.New("permission")
	}
	data, _ := json.Marshal(perms)
	return data, nil
}
