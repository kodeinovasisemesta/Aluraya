package app

import (
	"aluraya/backend/internal/modules/revenue"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

func TestSignedBillingGatewayProtocol(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	secret := bytes.Repeat([]byte{0x4a}, 32)
	var mode atomic.Int32
	var requests atomic.Int64
	provider := "synthetic-v1"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		body, _ := io.ReadAll(r.Body)
		var in struct {
			revenue.BillingGatewayRequest
			ExternalID string `json:"external_id"`
		}
		if json.Unmarshal(body, &in) != nil {
			t.Error("invalid outbound gateway JSON")
			w.WriteHeader(400)
			return
		}
		binding := "POST " + r.URL.Path + " " + in.RequestKey
		expected := gatewayMAC(secret, "request", r.Header.Get(gatewayTimeHeader), binding, body)
		if r.Method != "POST" || r.Header.Get(gatewaySignatureHeader) != expected || r.Header.Get("Idempotency-Key") != in.RequestKey {
			t.Error("gateway request was not source-bound and signed")
			w.WriteHeader(401)
			return
		}
		switch mode.Load() {
		case 3:
			w.Header().Set("Location", "/redirected")
			w.WriteHeader(307)
			return
		}
		status := "pending"
		if r.URL.Path == "/v1/lookup" || r.URL.Path == "/v1/refunds" {
			status = "confirmed"
		}
		result := gatewayEnvelope{Provider: provider, Operation: in.Operation, PaymentID: in.PaymentID, RefundID: in.RefundID, RequestKey: in.RequestKey, Amount: in.Amount, Currency: in.Currency, BillingGatewayResult: revenue.BillingGatewayResult{ExternalID: "SYN_" + in.Operation + "_" + in.RequestKey, Status: status, EvidenceRef: "SYNTHETIC_PROVIDER_EVIDENCE", OccurredAt: now}}
		if mode.Load() == 2 {
			result.Amount = "999.0000"
		}
		if mode.Load() == 4 {
			result.CheckoutURL = "https://unapproved.example.test/checkout"
		}
		encoded, _ := json.Marshal(result)
		stamp := strconv.FormatInt(now.Unix(), 10)
		if mode.Load() == 5 {
			stamp = strconv.FormatInt(now.Add(-6*time.Minute).Unix(), 10)
		}
		w.Header().Set(gatewayTimeHeader, stamp)
		signature := gatewayMAC(secret, "response", stamp, binding, encoded)
		if mode.Load() == 1 {
			signature = "bad"
		}
		w.Header().Set(gatewaySignatureHeader, signature)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(encoded)
	}))
	defer server.Close()
	origin, _ := url.Parse(server.URL)
	g := &signedBillingGateway{origin: origin, checkoutOrigin: server.URL, provider: provider, secret: secret, client: &http.Client{Transport: server.Client().Transport, Timeout: time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, now: func() time.Time { return now }}
	in := revenue.BillingGatewayRequest{Operation: "payment", FacilityID: "00000000-0000-4000-8000-000000000001", PaymentID: "00000000-0000-4000-8000-000000000002", RequestKey: "synthetic-payment-key", Amount: "100.0000", Currency: "IDR", OccurredAt: now}
	created, e := g.Create(context.Background(), in)
	if e != nil || created.Status != "pending" {
		t.Fatal("verified pending provider intent not preserved", e)
	}
	settled, e := g.Lookup(context.Background(), in, created.ExternalID)
	if e != nil || settled.Status != "confirmed" || settled.ExternalID != created.ExternalID {
		t.Fatal("verified provider lookup failed", e)
	}
	for _, bad := range []int32{1, 2, 3, 4, 5} {
		mode.Store(bad)
		before := requests.Load()
		if _, e = g.Lookup(context.Background(), in, created.ExternalID); e == nil {
			t.Fatalf("untrusted gateway mode %d confirmed money", bad)
		}
		if bad == 3 && requests.Load() != before+1 {
			t.Fatal("gateway followed redirect")
		}
	}
	mode.Store(0)
	refund := in
	refund.Operation = "refund"
	refund.RefundID = "00000000-0000-4000-8000-000000000003"
	refund.RequestKey = "synthetic-refund-key"
	refunded, e := g.Refund(context.Background(), refund, created.ExternalID)
	if e != nil || refunded.Status != "confirmed" {
		t.Fatal("verified refund response failed", e)
	}
	event := revenue.BillingProviderEvent{Kind: "payment", EventID: "SYNTHETIC_EVENT_1", FacilityID: in.FacilityID, PaymentID: in.PaymentID, ExternalID: created.ExternalID, Status: "confirmed", Amount: in.Amount, Currency: "IDR", EvidenceRef: "SYNTHETIC_CALLBACK_EVIDENCE", OccurredAt: now}
	data, _ := json.Marshal(event)
	headers := http.Header{}
	stamp := strconv.FormatInt(now.Unix(), 10)
	headers.Set(gatewayTimeHeader, stamp)
	headers.Set(gatewaySignatureHeader, gatewayMAC(secret, "callback", stamp, provider, data))
	if _, e = g.VerifyEvent(context.Background(), provider, headers, data); e != nil {
		t.Fatal("signed callback rejected", e)
	}
	tampered := append([]byte(nil), data...)
	tampered = bytes.Replace(tampered, []byte("100.0000"), []byte("900.0000"), 1)
	if _, e = g.VerifyEvent(context.Background(), provider, headers, tampered); e == nil {
		t.Fatal("tampered callback accepted")
	}
	if _, e = g.VerifyEvent(context.Background(), "other-provider", headers, data); e == nil {
		t.Fatal("callback accepted for wrong provider")
	}
}
func TestSignedBillingGatewayConfiguration(t *testing.T) {
	t.Setenv("PAYMENT_GATEWAY_DRIVER", "disabled")
	g, e := billingGatewayFromEnv("development")
	if e != nil || g != nil {
		t.Fatal("disabled gateway activated")
	}
	t.Setenv("PAYMENT_GATEWAY_DRIVER", "signed_gateway_v1")
	t.Setenv("PAYMENT_GATEWAY_URL", "http://127.0.0.1:9999")
	t.Setenv("PAYMENT_GATEWAY_PROVIDER", "synthetic-v1")
	t.Setenv("PAYMENT_GATEWAY_SECRET", base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0x6b}, 32)))
	t.Setenv("PAYMENT_GATEWAY_TIMEOUT", "200ms")
	t.Setenv("PAYMENT_CHECKOUT_ORIGIN", "")
	if g, e = billingGatewayFromEnv("test"); e != nil || g == nil {
		t.Fatal("explicit local test gateway unavailable", e)
	}
	if _, e = billingGatewayFromEnv("production"); e == nil {
		t.Fatal("production accepted insecure HTTP gateway")
	}
	for _, value := range []string{"https://user:pass@example.test", "https://example.test/path", "https://example.test/?secret=value", "file:///tmp/gateway"} {
		if _, e = gatewayOrigin(value, "test"); e == nil {
			t.Fatal("invalid gateway origin accepted")
		}
	}
}
