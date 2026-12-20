package identity

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"strings"
	"sync"
	"testing"

	"aluraya/backend/internal/platform/audit"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestParseTrustedProxies(t *testing.T) {
	got, err := parseTrustedProxies(" 172.18.0.0/16, 10.0.0.5 ,fd00::/8")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"172.18.0.0/16", "10.0.0.5/32", "fd00::/8"}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i := range want {
		if got[i].String() != want[i] {
			t.Fatalf("got %v want %v", got, want)
		}
	}
	if got, err := parseTrustedProxies(""); err != nil || len(got) != 0 {
		t.Fatal("empty list must trust no proxy")
	}
	for _, bad := range []string{"web", "0.0.0.0/0", "::/0", "172.18.0.0/33"} {
		if _, err := parseTrustedProxies(bad); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
}

func TestClientIP(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("172.18.0.0/16")}
	cases := []struct {
		name, remote, header, want string
		proxies                    []netip.Prefix
	}{
		{"no proxy configured ignores header", "172.18.0.3:5000", "203.0.113.7", "172.18.0.3", nil},
		{"trusted proxy forwards client", "172.18.0.3:5000", "203.0.113.7", "203.0.113.7", trusted},
		{"trusted proxy forwards IPv6 client", "172.18.0.3:5000", "2001:db8::1", "2001:db8::1", trusted},
		{"untrusted peer cannot spoof", "198.51.100.9:5000", "203.0.113.7", "198.51.100.9", trusted},
		{"trusted proxy without header", "172.18.0.3:5000", "", "172.18.0.3", trusted},
		{"invalid header falls back to peer", "172.18.0.3:5000", "203.0.113.7, 10.0.0.1", "172.18.0.3", trusted},
		{"IPv4-mapped peer is matched", "[::ffff:172.18.0.3]:5000", "203.0.113.7", "203.0.113.7", trusted},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/api/v1/auth/login", nil)
			r.RemoteAddr = c.remote
			if c.header != "" {
				r.Header.Set(clientIPHeader, c.header)
			}
			if got := clientIP(r, c.proxies); got != c.want {
				t.Fatalf("got %q want %q", got, c.want)
			}
		})
	}
}

// TestLoginLimitIntegration covers paket 0.4: staff behind one address (NAT or
// the web proxy) must not lock each other out, while password guessing stays
// limited per address and per account.
func TestLoginLimitIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to a migrated disposable PostgreSQL database")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal("connect test database")
	}
	raw, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = raw.Close() })
	cfg := testConfig()
	cfg.TrustedProxies = []netip.Prefix{netip.MustParsePrefix("fd01::/16")}
	svc, err := New(db, cfg)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	svc.RegisterRoutes(mux)
	newID := func() string {
		v, e := audit.NewID()
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	// The limiter is durable in PostgreSQL: run-specific synthetic addresses
	// keep repeated or concurrent runs out of each other's buckets.
	runIP := func(prefix byte) string {
		b, e := hex.DecodeString(strings.ReplaceAll(newID(), "-", ""))
		if e != nil {
			t.Fatal(e)
		}
		b[0], b[1] = 0xfd, prefix
		return net.IP(b).String()
	}
	facility, unit := newID(), newID()
	password := "synthetic-very-strong-password"
	cheap, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	var created []string
	t.Cleanup(func() {
		for _, uid := range created {
			_ = db.Where("user_id = ?", uid).Delete(&session{}).Error
			_ = db.Delete(&User{}, "id = ?", uid).Error
		}
	})
	newStaff := func() User {
		t.Helper()
		uid := newID()
		u := User{ID: uid, Email: "staf-" + uid + "@example.test", Name: "Synthetic Staff", Role: "finance_viewer",
			FacilityID: facility, UnitID: unit, Active: true, PasswordHash: string(cheap), MFALastStep: -1, RecoveryHashes: json.RawMessage(`[]`)}
		if err := db.Create(&u).Error; err != nil {
			t.Fatal("create staff: ", err)
		}
		created = append(created, uid)
		return u
	}
	login := func(email, pass, remote, forwarded string) int {
		data, _ := json.Marshal(map[string]string{"email": email, "password": pass})
		r := httptest.NewRequest("POST", "/api/v1/auth/login", bytes.NewReader(data))
		r.RemoteAddr = net.JoinHostPort(remote, "10000")
		if forwarded != "" {
			r.Header.Set(clientIPHeader, forwarded)
		}
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "http://localhost:3000")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w.Code
	}

	t.Run("40 staf login bersamaan dari satu alamat tidak terkunci", func(t *testing.T) {
		shared := runIP(0x00)
		staff := make([]User, 40)
		for i := range staff {
			staff[i] = newStaff()
		}
		codes := make([]int, len(staff))
		var wg sync.WaitGroup
		for i, u := range staff {
			wg.Add(1)
			go func(i int, email string) {
				defer wg.Done()
				codes[i] = login(email, password, shared, "")
			}(i, u.Email)
		}
		wg.Wait()
		for i, code := range codes {
			if code != 200 {
				t.Fatalf("staf ke-%d mendapat %d", i+1, code)
			}
		}
	})

	t.Run("tebakan sandi dari satu alamat tetap dibatasi", func(t *testing.T) {
		attacker := runIP(0x00)
		for i := 0; i < 30; i++ {
			if code := login("tidak-ada-"+newID()+"@example.test", "wrong-password-guess", attacker, ""); code != 401 {
				t.Fatalf("percobaan gagal ke-%d mendapat %d", i+1, code)
			}
		}
		if code := login(newStaff().Email, password, attacker, ""); code != 429 {
			t.Fatalf("alamat yang sudah 30 kali gagal mendapat %d, seharusnya 429", code)
		}
		if code := login(newStaff().Email, password, runIP(0x00), ""); code != 200 {
			t.Fatalf("alamat lain ikut terkunci: %d", code)
		}
	})

	t.Run("batas per akun tetap berlaku", func(t *testing.T) {
		u := newStaff()
		for i := 0; i < 10; i++ {
			if code := login(u.Email, "wrong-password-guess", runIP(0x00), ""); code != 401 {
				t.Fatalf("percobaan ke-%d mendapat %d", i+1, code)
			}
		}
		if code := login(u.Email, password, runIP(0x00), ""); code != 429 {
			t.Fatalf("akun yang sudah 10 kali dicoba mendapat %d, seharusnya 429", code)
		}
	})

	t.Run("IP asli dari proxy tepercaya dipakai, dari peer lain diabaikan", func(t *testing.T) {
		proxy := runIP(0x01) // fd01::/16 is the trusted proxy range
		blocked := runIP(0x00)
		for i := 0; i < 30; i++ {
			login("tidak-ada-"+newID()+"@example.test", "wrong-password-guess", proxy, blocked)
		}
		if code := login(newStaff().Email, password, proxy, blocked); code != 429 {
			t.Fatalf("klien yang diblokir lolos lewat proxy: %d", code)
		}
		if code := login(newStaff().Email, password, proxy, runIP(0x00)); code != 200 {
			t.Fatalf("klien lain di belakang proxy ikut terkunci: %d", code)
		}
		// A peer outside the trusted range cannot borrow a fresh address.
		if code := login(newStaff().Email, password, blocked, runIP(0x00)); code != 429 {
			t.Fatalf("header dari peer tak tepercaya dipercaya: %d", code)
		}
	})
}
