package pharmacy

import (
	"context"
	"encoding/json"
	"testing"

	"gorm.io/gorm"
)

func TestPaymentStatusD1(t *testing.T) {
	for _, c := range []struct {
		flag    string
		covered bool
		want    string
	}{
		{"", false, PaymentAwaiting}, // umum, belum ada invoice terbit
		{"", true, PaymentPayer},     // BPJS/asuransi, belum ada invoice terbit
		{PaymentAwaiting, true, PaymentAwaiting},
		{PaymentPaid, false, PaymentPaid},
		{PaymentPayer, false, PaymentPayer},
		{"aneh", false, PaymentAwaiting},
	} {
		if got := paymentStatus(c.flag, c.covered); got != c.want {
			t.Errorf("%q covered=%v: got %s want %s", c.flag, c.covered, got, c.want)
		}
	}
}

func TestWithPaymentAddsMarkerOnly(t *testing.T) {
	s := &DispensingService{}
	items := []json.RawMessage{json.RawMessage(`{"id":"o1","encounter_id":"e1","status":"active"}`), json.RawMessage(`{"id":"o2","encounter_id":"e2"}`), json.RawMessage(`{"id":"o3"}`)}
	same, e := s.withPayment(context.Background(), nil, "f", items)
	if e != nil || string(same[0]) != string(items[0]) {
		t.Fatal("unwired readers must leave items unchanged")
	}
	var asked []string
	s.SetPaymentReaders(func(_ context.Context, _ *gorm.DB, f string, ids []string) (map[string]string, error) {
		asked = ids
		return map[string]string{"e1": PaymentPaid}, nil
	}, func(context.Context, *gorm.DB, string, []string) (map[string]bool, error) {
		return map[string]bool{"e2": true}, nil
	})
	out, e := s.withPayment(context.Background(), nil, "f", items)
	if e != nil || len(asked) != 2 {
		t.Fatalf("readers called with %v: %v", asked, e)
	}
	want := []string{"paid", "payer", ""}
	for i, raw := range out {
		var v struct {
			ID            string `json:"id"`
			Status        string `json:"status"`
			PaymentStatus string `json:"payment_status"`
		}
		if json.Unmarshal(raw, &v) != nil || v.PaymentStatus != want[i] {
			t.Errorf("item %d: %s", i, raw)
		}
		if i == 0 && v.Status != "active" {
			t.Error("other fields must be kept")
		}
	}
}
