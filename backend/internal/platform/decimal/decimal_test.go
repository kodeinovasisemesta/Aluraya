package decimal

import (
	"database/sql"
	"encoding/json"
	"errors"
	_ "github.com/jackc/pgx/v5/stdlib"
	"net/url"
	"os"
	"strings"
	"testing"
)

func TestDecimalParseScanJSONAndFiniteBounds(t *testing.T) {
	cases := map[string]string{"0": "0.0000", "-0.0000": "0.0000", "1.2": "1.2000", "-0.0001": "-0.0001", "9999999999999999.9999": "9999999999999999.9999"}
	for input, want := range cases {
		d, e := Parse(input)
		if e != nil || d.String() != want {
			t.Fatalf("parse %q: %s %v", input, d.String(), e)
		}
		value, e := d.Value()
		if e != nil || value != want {
			t.Fatal("Valuer changed scale")
		}
		var scanned Decimal
		if e = scanned.Scan([]byte(want)); e != nil || scanned.Cmp(d) != 0 {
			t.Fatal("Scanner lost precision")
		}
		encoded, e := json.Marshal(d)
		if e != nil || string(encoded) != `"`+want+`"` {
			t.Fatal("money JSON must be a decimal string")
		}
		var decoded Decimal
		if e = json.Unmarshal(encoded, &decoded); e != nil || decoded.Cmp(d) != 0 {
			t.Fatal("JSON precision lost")
		}
	}
	for _, bad := range []string{"", " 1", "1 ", "+1", ".1", "1.", "1.00001", "1e3", "NaN", "Infinity", "-Infinity", "10000000000000000.0000"} {
		if _, e := Parse(bad); e == nil {
			t.Fatalf("unsafe decimal accepted: %q", bad)
		}
	}
	for _, raw := range []string{`1.2`, `null`, `true`, `"NaN"`, `"1e2"`} {
		var d Decimal
		if json.Unmarshal([]byte(raw), &d) == nil {
			t.Fatal("non-string or nonfinite money JSON accepted")
		}
	}
	for _, v := range []any{float64(1.25), nil, true} {
		var d Decimal
		if d.Scan(v) == nil {
			t.Fatal("unsafe Scanner input accepted")
		}
	}
}
func TestHalfUpOverflowAndImmutableArithmetic(t *testing.T) {
	a := MustParse("0.5000")
	rounded, e := a.RoundIDR()
	if e != nil || rounded.String() != "1.0000" {
		t.Fatal("half-up IDR tie wrong")
	}
	negative := MustParse("-0.5000")
	rounded, e = negative.RoundIDR()
	if e != nil || rounded.String() != "-1.0000" {
		t.Fatal("negative half-up tie wrong")
	}
	half := MustParse("0.5")
	tiny := MustParse("0.0001")
	product, e := tiny.Mul(half)
	if e != nil || product.String() != "0.0001" {
		t.Fatal("scale8 toscale4 half-up tie wrong")
	}
	percent, e := tiny.Percent(MustParse("50"))
	if e != nil || percent.String() != "0.0001" {
		t.Fatal("percentage half-up tie wrong")
	}
	if tiny.String() != "0.0001" || half.String() != "0.5000" {
		t.Fatal("arithmetic mutated an operand")
	}
	max := MustParse("9999999999999999.9999")
	if _, e = max.Add(tiny); !errors.Is(e, ErrOverflow) {
		t.Fatal("add overflow accepted")
	}
	if _, e = max.Mul(MustParse("2")); !errors.Is(e, ErrOverflow) {
		t.Fatal("multiply overflow accepted")
	}
	if _, e = max.RoundIDR(); !errors.Is(e, ErrOverflow) {
		t.Fatal("IDR rounding overflow accepted")
	}
}
func TestPostgreSQLNumericScannerValuer(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set disposable _test TEST_DATABASE_URL")
	}
	u, e := url.Parse(dsn)
	if e != nil || !strings.HasSuffix(u.Path, "_test") {
		t.Fatal("requires dedicated _test DB")
	}
	db, e := sql.Open("pgx", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	for _, value := range []string{"0", "1.2345", "9999999999999999.9999", "-1234.5000"} {
		original := MustParse(value)
		var got Decimal
		if e = db.QueryRow("SELECT $1::numeric(20,4)", original).Scan(&got); e != nil || got.Cmp(original) != 0 {
			t.Fatalf("PostgreSQL numeric precision: %v", e)
		}
	}
	var rejected Decimal
	if e = db.QueryRow("SELECT 'NaN'::numeric").Scan(&rejected); e == nil {
		t.Fatal("PostgreSQL NaN bypassed Scanner")
	}
}
