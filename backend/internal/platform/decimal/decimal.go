// Package decimal implements finite numeric(20,4) values without float conversion.
// Multiplication, percentages and final IDR rounding use explicit half-up rules.
package decimal

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"math/big"
	"regexp"
	"strconv"
	"strings"
)

type Decimal struct{ units *big.Int }

var syntax = regexp.MustCompile(`^-?[0-9]+(?:\.[0-9]{1,4})?$`)
var scale = big.NewInt(10000)
var maximum = func() *big.Int { v, _ := new(big.Int).SetString("99999999999999999999", 10); return v }()
var ErrInvalid = errors.New("finite decimal string with at most four fraction digits required")
var ErrOverflow = errors.New("numeric(20,4) overflow")

func checked(v *big.Int) (Decimal, error) {
	if new(big.Int).Abs(v).Cmp(maximum) > 0 {
		return Decimal{}, ErrOverflow
	}
	return Decimal{units: new(big.Int).Set(v)}, nil
}
func (d Decimal) raw() *big.Int {
	if d.units == nil {
		return new(big.Int)
	}
	return new(big.Int).Set(d.units)
}
func Parse(v string) (Decimal, error) {
	if len(v) > 26 || !syntax.MatchString(v) {
		return Decimal{}, ErrInvalid
	}
	negative := strings.HasPrefix(v, "-")
	v = strings.TrimPrefix(v, "-")
	parts := strings.Split(v, ".")
	fraction := ""
	if len(parts) == 2 {
		fraction = parts[1]
	}
	fraction += strings.Repeat("0", 4-len(fraction))
	n, ok := new(big.Int).SetString(parts[0]+fraction, 10)
	if !ok {
		return Decimal{}, ErrInvalid
	}
	if negative {
		n.Neg(n)
	}
	return checked(n)
}
func MustParse(v string) Decimal {
	d, e := Parse(v)
	if e != nil {
		panic(e)
	}
	return d
}
func (d Decimal) String() string {
	n := d.raw()
	negative := n.Sign() < 0
	n.Abs(n)
	v := n.String()
	if len(v) < 5 {
		v = strings.Repeat("0", 5-len(v)) + v
	}
	v = v[:len(v)-4] + "." + v[len(v)-4:]
	if negative {
		v = "-" + v
	}
	return v
}
func (d Decimal) IsZero() bool                   { return d.raw().Sign() == 0 }
func (d Decimal) Sign() int                      { return d.raw().Sign() }
func (d Decimal) Cmp(v Decimal) int              { return d.raw().Cmp(v.raw()) }
func (d Decimal) Add(v Decimal) (Decimal, error) { return checked(new(big.Int).Add(d.raw(), v.raw())) }
func (d Decimal) Sub(v Decimal) (Decimal, error) { return checked(new(big.Int).Sub(d.raw(), v.raw())) }
func (d Decimal) Neg() (Decimal, error)          { return checked(new(big.Int).Neg(d.raw())) }
func roundedDivide(n, den *big.Int) *big.Int {
	negative := n.Sign() < 0
	n = new(big.Int).Abs(n)
	q, r := new(big.Int), new(big.Int)
	q.QuoRem(n, den, r)
	if new(big.Int).Mul(r, big.NewInt(2)).Cmp(den) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	if negative {
		q.Neg(q)
	}
	return q
}

// Mul returns a four-decimal half-up product; intermediate multiplication has
// arbitrary precision and overflow is checked after scaling, never truncated.
func (d Decimal) Mul(v Decimal) (Decimal, error) {
	return checked(roundedDivide(new(big.Int).Mul(d.raw(), v.raw()), scale))
}
func (d Decimal) Percent(percent Decimal) (Decimal, error) {
	return checked(roundedDivide(new(big.Int).Mul(d.raw(), percent.raw()), big.NewInt(1000000)))
}
func (d Decimal) RoundIDR() (Decimal, error) {
	return checked(new(big.Int).Mul(roundedDivide(d.raw(), scale), scale))
}
func (d Decimal) IsInteger() bool { return new(big.Int).Rem(d.raw(), scale).Sign() == 0 }
func Min(a, b Decimal) Decimal {
	if a.Cmp(b) <= 0 {
		return a
	}
	return b
}
func (d Decimal) Value() (driver.Value, error) {
	if _, e := checked(d.raw()); e != nil {
		return nil, e
	}
	return d.String(), nil
}
func (d *Decimal) Scan(value any) error {
	if d == nil {
		return ErrInvalid
	}
	var text string
	switch v := value.(type) {
	case string:
		text = v
	case []byte:
		text = string(v)
	case int64:
		text = strconv.FormatInt(v, 10)
	default:
		return ErrInvalid
	}
	v, e := Parse(text)
	if e != nil {
		return e
	}
	*d = v
	return nil
}
func (d Decimal) MarshalJSON() ([]byte, error) { return json.Marshal(d.String()) }
func (d *Decimal) UnmarshalJSON(raw []byte) error {
	var text string
	if json.Unmarshal(raw, &text) != nil {
		return ErrInvalid
	}
	return d.Scan(text)
}
func (Decimal) GormDataType() string { return "numeric(20,4)" }
