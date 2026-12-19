// Package files stores uploads privately. Quarantined/unscanned files are never downloadable.
package files

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"aluraya/backend/internal/modules/identity"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/gorm"
)

type Config struct {
	StorageDir    string
	MaxBytes      int64
	ClamAVAddress string
	ScanTimeout   time.Duration
}

func ConfigFromEnv() (Config, error) {
	c := Config{StorageDir: os.Getenv("FILE_STORAGE_DIR"), MaxBytes: 10 << 20, ClamAVAddress: os.Getenv("CLAMAV_ADDR"), ScanTimeout: 20 * time.Second}
	if c.StorageDir == "" {
		c.StorageDir = "./data/files"
	}
	if c.ClamAVAddress == "" {
		c.ClamAVAddress = "127.0.0.1:3310"
	}
	var err error
	if value := os.Getenv("FILE_MAX_BYTES"); value != "" {
		c.MaxBytes, err = strconv.ParseInt(value, 10, 64)
		if err != nil {
			return c, errors.New("invalid FILE_MAX_BYTES")
		}
	}
	if value := os.Getenv("CLAMAV_TIMEOUT"); value != "" {
		c.ScanTimeout, err = time.ParseDuration(value)
		if err != nil {
			return c, errors.New("invalid CLAMAV_TIMEOUT")
		}
	}
	if c.MaxBytes < 1 || c.MaxBytes > 50<<20 {
		return c, errors.New("FILE_MAX_BYTES must be between 1 and 52428800")
	}
	if c.ScanTimeout < time.Second || c.ScanTimeout > time.Minute {
		return c, errors.New("CLAMAV_TIMEOUT must be between 1s and 1m")
	}
	return c, nil
}

type File struct {
	ID           string     `json:"id"`
	FacilityID   string     `json:"facility_id"`
	UnitID       string     `json:"unit_id"`
	OwnerID      string     `json:"owner_id"`
	StorageKey   string     `json:"-"`
	OriginalName string     `json:"original_name"`
	MIMEType     string     `json:"mime_type"`
	ByteSize     int64      `json:"byte_size"`
	SHA256       string     `json:"sha256"`
	Status       string     `json:"status"`
	CreatedAt    time.Time  `json:"created_at"`
	ScannedAt    *time.Time `json:"scanned_at,omitempty"`
}

func (File) TableName() string { return "private_files.files" }

type Service struct {
	db      *gorm.DB
	cfg     Config
	scanner Scanner
}

func New(db *gorm.DB, cfg Config, scanner Scanner) (*Service, error) {
	if db == nil || scanner == nil || cfg.StorageDir == "" || cfg.MaxBytes < 1 || cfg.MaxBytes > 50<<20 {
		return nil, errors.New("files configuration invalid")
	}
	absolute, err := filepath.Abs(cfg.StorageDir)
	if err != nil {
		return nil, errors.New("invalid file storage directory")
	}
	cfg.StorageDir = absolute
	for _, dir := range []string{absolute, filepath.Join(absolute, "quarantine"), filepath.Join(absolute, "ready")} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return nil, errors.New("cannot initialize file storage")
		}
		info, err := os.Lstat(dir)
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return nil, errors.New("file storage must use private directories")
		}
	}
	return &Service{db: db, cfg: cfg, scanner: scanner}, nil
}

func (s *Service) RegisterRoutes(mux *http.ServeMux, auth *identity.Service) {
	mux.Handle("GET /api/v1/files", auth.Require("files.read")(http.HandlerFunc(s.list)))
	mux.Handle("POST /api/v1/files", auth.Require("files.write")(http.HandlerFunc(s.upload)))
	mux.Handle("GET /api/v1/files/scan-status", auth.Require("files.read")(http.HandlerFunc(s.scanStatus)))
	mux.Handle("GET /api/v1/files/{id}", auth.Require("files.read")(http.HandlerFunc(s.metadata(auth))))
	mux.Handle("GET /api/v1/files/{id}/download", auth.Require("files.read")(http.HandlerFunc(s.download(auth))))
}

func respond(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func fail(w http.ResponseWriter, status int, code string) {
	respond(w, status, map[string]string{"error": code})
}

var validID = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)

func cleanName(value string) string {
	name := path.Base(strings.ReplaceAll(value, "\\", "/"))
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, name)
	runes := []rune(name)
	if len(runes) > 180 {
		name = string(runes[:180])
	}
	if strings.TrimSpace(name) == "" || name == "." || name == ".." || name == "/" {
		return "document"
	}
	return name
}

func permittedMIME(header []byte) (string, bool) {
	detected := strings.Split(http.DetectContentType(header), ";")[0]
	switch detected {
	case "application/pdf", "image/png", "image/jpeg":
		return detected, true
	case "text/plain":
		lower := strings.ToLower(string(header))
		for _, active := range []string{"<svg", "<html", "<!doctype html", "<script"} {
			if strings.Contains(lower, active) {
				return "", false
			}
		}
		return detected, true
	default:
		return "", false
	}
}

func safeText(value []byte) bool {
	if !utf8.Valid(value) {
		return false
	}
	lower := strings.ToLower(string(value))
	for _, active := range []string{"<svg", "<html", "<!doctype html", "<script"} {
		if strings.Contains(lower, active) {
			return false
		}
	}
	return true
}

func (s *Service) upload(w http.ResponseWriter, r *http.Request) {
	p, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		fail(w, 401, "authentication_required")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, s.cfg.MaxBytes+64*1024)
	reader, err := r.MultipartReader()
	if err != nil {
		fail(w, 400, "multipart_file_required")
		return
	}
	part, err := reader.NextPart()
	if err != nil || part.FormName() != "file" || part.FileName() == "" {
		fail(w, 400, "single_file_required")
		return
	}
	defer part.Close()
	id, err := audit.NewID()
	if err != nil {
		fail(w, 503, "upload_unavailable")
		return
	}
	quarantinePath := filepath.Join(s.cfg.StorageDir, "quarantine", id)
	f, err := os.OpenFile(quarantinePath, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		fail(w, 503, "storage_unavailable")
		return
	}
	defer f.Close()
	keep := false
	defer func() {
		if !keep {
			_ = os.Remove(quarantinePath)
		}
	}()
	hasher := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, hasher), io.LimitReader(part, s.cfg.MaxBytes+1))
	if n > s.cfg.MaxBytes {
		fail(w, 413, "file_too_large")
		return
	}
	if err != nil || n == 0 {
		fail(w, 400, "invalid_upload")
		return
	}
	if next, nextErr := reader.NextPart(); nextErr != io.EOF || next != nil {
		fail(w, 400, "single_file_required")
		return
	}
	if _, err = f.Seek(0, 0); err != nil {
		fail(w, 503, "storage_unavailable")
		return
	}
	header := make([]byte, 512)
	count, readErr := f.Read(header)
	if readErr != nil && readErr != io.EOF {
		fail(w, 503, "storage_unavailable")
		return
	}
	media, allowed := permittedMIME(header[:count])
	if !allowed {
		fail(w, 415, "unsupported_file_type")
		return
	}
	if _, err = f.Seek(0, 0); err != nil {
		fail(w, 503, "storage_unavailable")
		return
	}
	if media == "text/plain" {
		contents, err := io.ReadAll(f)
		if err != nil || !safeText(contents) {
			fail(w, 415, "unsupported_file_type")
			return
		}
		if _, err = f.Seek(0, 0); err != nil {
			fail(w, 503, "storage_unavailable")
			return
		}
	}
	meta := File{ID: id, FacilityID: p.FacilityID, UnitID: p.UnitID, OwnerID: p.ID, StorageKey: id, OriginalName: cleanName(part.FileName()), MIMEType: media, ByteSize: n, SHA256: hex.EncodeToString(hasher.Sum(nil)), Status: "quarantined", CreatedAt: time.Now().UTC()}
	err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&meta).Error; err != nil {
			return err
		}
		return s.record(r.Context(), tx, p, "file.upload_quarantined", id, "pending", httpserver.RequestID(r.Context()))
	})
	if err != nil {
		fail(w, 503, "upload_unavailable")
		return
	}
	keep = true
	if err = f.Sync(); err != nil {
		fail(w, 503, "storage_unavailable")
		return
	}
	scanErr := s.scanner.Scan(r.Context(), f)
	status, httpStatus := "clean", http.StatusCreated
	if errors.Is(scanErr, ErrInfected) {
		status, httpStatus = "infected", http.StatusUnprocessableEntity
	} else if scanErr != nil {
		status, httpStatus = "scan_failed", http.StatusServiceUnavailable
	}
	if status == "clean" {
		if err = os.Rename(quarantinePath, filepath.Join(s.cfg.StorageDir, "ready", id)); err != nil {
			status, httpStatus = "scan_failed", http.StatusServiceUnavailable
		}
	}
	now := time.Now().UTC()
	err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&File{}).Where("id = ? AND status = ?", id, "quarantined").Updates(map[string]any{"status": status, "scanned_at": now}).Error; err != nil {
			return err
		}
		return s.record(r.Context(), tx, p, "file.scan_completed", id, status, httpserver.RequestID(r.Context()))
	})
	if err != nil {
		fail(w, 503, "scan_result_unavailable")
		return
	}
	meta.Status = status
	meta.ScannedAt = &now
	respond(w, httpStatus, meta)
}

func (s *Service) record(ctx context.Context, tx *gorm.DB, p identity.Principal, action, id, outcome, requestID string) error {
	return audit.Record(ctx, tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: action, ObjectType: "private_file", ObjectID: id, Outcome: outcome, RequestID: requestID})
}

func (s *Service) visible(r *http.Request, auth *identity.Service) (File, identity.Principal, error) {
	p, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		return File{}, p, errors.New("not authorized")
	}
	id := r.PathValue("id")
	if !validID.MatchString(id) {
		return File{}, p, gorm.ErrRecordNotFound
	}
	var meta File
	if err := s.db.WithContext(r.Context()).Where("id = ? AND facility_id = ?", id, p.FacilityID).Take(&meta).Error; err != nil {
		return meta, p, err
	}
	allowed, err := auth.AuthorizeScope(r.Context(), p, "files.read", meta.FacilityID, meta.UnitID, "")
	if err != nil || !allowed || (meta.OwnerID != p.ID && p.Role != "admin") {
		return meta, p, gorm.ErrRecordNotFound
	}
	return meta, p, nil
}

func (s *Service) metadata(auth *identity.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		meta, p, err := s.visible(r, auth)
		if err != nil {
			fail(w, 404, "file_not_found")
			return
		}
		if err = s.record(r.Context(), s.db, p, "file.metadata_read", meta.ID, "allowed", httpserver.RequestID(r.Context())); err != nil {
			fail(w, 503, "audit_unavailable")
			return
		}
		respond(w, 200, meta)
	}
}

func (s *Service) download(auth *identity.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		meta, p, err := s.visible(r, auth)
		if err != nil || meta.Status != "clean" {
			fail(w, 404, "file_not_found")
			return
		}
		s.serve(w, r, p.ID, meta)
	}
}

// Lookup returns a file's metadata within a facility. It does not check access:
// callers that link files to their own records (for example episode documents)
// authorize through that record.
func Lookup(ctx context.Context, tx *gorm.DB, facility, id string) (File, error) {
	var meta File
	id = strings.ToLower(id)
	if !validID.MatchString(id) {
		return meta, gorm.ErrRecordNotFound
	}
	err := tx.WithContext(ctx).Where("id = ? AND facility_id = ?", id, facility).Take(&meta).Error
	return meta, err
}

// ServeClean streams a clean file for a caller that has already authorized the
// actor through its own record. It writes the error response itself.
func (s *Service) ServeClean(w http.ResponseWriter, r *http.Request, actorID, facility, id string) {
	meta, err := Lookup(r.Context(), s.db, facility, id)
	if err != nil || meta.Status != "clean" {
		fail(w, 404, "file_not_found")
		return
	}
	s.serve(w, r, actorID, meta)
}

func (s *Service) serve(w http.ResponseWriter, r *http.Request, actorID string, meta File) {
	if !validID.MatchString(meta.StorageKey) {
		fail(w, 503, "file_unavailable")
		return
	}
	f, err := os.Open(filepath.Join(s.cfg.StorageDir, "ready", meta.StorageKey))
	if err != nil {
		fail(w, 503, "file_unavailable")
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() != meta.ByteSize {
		fail(w, 503, "file_unavailable")
		return
	}
	hasher := sha256.New()
	if _, err = io.Copy(hasher, f); err != nil || hex.EncodeToString(hasher.Sum(nil)) != meta.SHA256 {
		fail(w, 503, "file_integrity_failed")
		return
	}
	if _, err = f.Seek(0, 0); err != nil {
		fail(w, 503, "file_unavailable")
		return
	}
	facility := meta.FacilityID
	if err = audit.Record(r.Context(), s.db, audit.Event{ActorID: &actorID, FacilityID: &facility, Action: "file.download", ObjectType: "private_file", ObjectID: meta.ID, Outcome: "allowed", RequestID: httpserver.RequestID(r.Context())}); err != nil {
		fail(w, 503, "audit_unavailable")
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'")
	w.Header().Set("Content-Type", meta.MIMEType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": meta.OriginalName}))
	http.ServeContent(w, r, meta.OriginalName, meta.CreatedAt, f)
}

func (s *Service) list(w http.ResponseWriter, r *http.Request) {
	p, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		fail(w, 401, "authentication_required")
		return
	}
	q := s.db.WithContext(r.Context()).Where("facility_id = ?", p.FacilityID)
	if p.Role != "admin" {
		q = q.Where("owner_id = ? AND unit_id = ?", p.ID, p.UnitID)
	}
	items := []File{}
	if err := q.Order("created_at DESC").Limit(50).Find(&items).Error; err != nil {
		fail(w, 503, "files_unavailable")
		return
	}
	if err := s.record(r.Context(), s.db, p, "file.list", "", "allowed", httpserver.RequestID(r.Context())); err != nil {
		fail(w, 503, "audit_unavailable")
		return
	}
	respond(w, 200, map[string]any{"items": items})
}

func (s *Service) scanStatus(w http.ResponseWriter, r *http.Request) {
	checker, ok := s.scanner.(interface{ Ping(context.Context) error })
	if !ok {
		fail(w, 503, "scanner_unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	if err := checker.Ping(ctx); err != nil {
		respond(w, 503, map[string]string{"status": "unavailable"})
		return
	}
	respond(w, 200, map[string]string{"status": "ready"})
}
