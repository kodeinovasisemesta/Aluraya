package app

import (
	"bytes"
	"encoding/base64"
	"net/http"
	"testing"
	"time"
)

func TestOfflineConnectorConfiguration(t *testing.T) {
	for _, key := range []string{
		"SATUSEHAT_MODE", "SATUSEHAT_SANDBOX_ORGANIZATION_ID", "SATUSEHAT_SANDBOX_UNIT_ID",
		"SATUSEHAT_SANDBOX_LOCATION_ID", "SATUSEHAT_SANDBOX_STAFF_ID", "SATUSEHAT_SANDBOX_PRACTITIONER_ID",
		"PAYMENT_GATEWAY_DRIVER", "PAYMENT_CHECKOUT_ORIGIN", "PAYMENT_GATEWAY_TIMEOUT",
	} {
		t.Setenv(key, "")
	}
	check := func(env, satusehatMode, payment string) {
		t.Helper()
		if got := InspectConnectorConfiguration(env); got != (ConnectorConfiguration{SATUSEHAT: satusehatMode, Gateway: payment}) {
			t.Errorf("unexpected preflight statuses: %+v", got)
		}
	}
	check("test", "not_configured", "not_configured")
	t.Setenv("SATUSEHAT_MODE", "sandbox")
	t.Setenv("SATUSEHAT_SANDBOX_CLIENT_ID", "test")
	t.Setenv("SATUSEHAT_SANDBOX_CLIENT_SECRET", "synthetic")
	t.Setenv("SATUSEHAT_SANDBOX_FACILITY_ID", "00000000-0000-4000-8000-000000000001")
	check("test", "sandbox_patient_only", "not_configured")
	t.Setenv("SATUSEHAT_SANDBOX_ORGANIZATION_ID", "SYN")
	check("test", "invalid_configuration", "not_configured")
	t.Setenv("SATUSEHAT_SANDBOX_UNIT_ID", "00000000-0000-4000-8000-000000000002")
	t.Setenv("SATUSEHAT_SANDBOX_LOCATION_ID", "00000000-0000-4000-8000-000000000003")
	t.Setenv("SATUSEHAT_SANDBOX_STAFF_ID", "00000000-0000-4000-8000-000000000004")
	t.Setenv("SATUSEHAT_SANDBOX_PRACTITIONER_ID", "SYN")
	t.Setenv("PAYMENT_GATEWAY_DRIVER", "signed_gateway_v1")
	t.Setenv("PAYMENT_GATEWAY_URL", "http://127.0.0.1:9000")
	t.Setenv("PAYMENT_GATEWAY_PROVIDER", "synthetic")
	t.Setenv("PAYMENT_GATEWAY_SECRET", "bad")
	check("test", "sandbox_configured", "invalid_configuration")
	t.Setenv("PAYMENT_GATEWAY_SECRET", base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0x4a}, 32)))
	check("development", "sandbox_configured", "configured_unverified")
	check("production", "invalid_configuration", "invalid_configuration")
}

// A fixed vector generated independently with Node's crypto.createHmac.
// Generating both MACs with gatewayMAC would hide protocol changes from tests.
func TestGatewayCallbackReference(t *testing.T) {
	const payload = `{"kind":"payment","facility_id":"00000000-0000-4000-8000-000000000001","event_id":"SYN_EVENT_1","payment_id":"00000000-0000-4000-8000-000000000002","external_id":"SYN_EXTERNAL_1","status":"confirmed","amount":"350000.0000","currency":"IDR","evidence_ref":"SYNTHETIC_PROOF","occurred_at":"2026-12-17T00:00:00Z"}`
	header := http.Header{}
	header.Set("X-Aluraya-Gateway-Time", "1797465600")
	header.Set("X-Aluraya-Gateway-Signature", "382568c7471397250cbe8a20d91983e50b8a6894756e73ee2270ba0ec65d1ae3")
	now := time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
	gateway := signedBillingGateway{provider: "synthetic-v1", secret: bytes.Repeat([]byte{0x4a}, 32), now: func() time.Time { return now }}
	event, err := gateway.VerifyEvent(t.Context(), gateway.provider, header, []byte(payload))
	if err != nil || event.Kind != "payment" || event.Status != "confirmed" || event.PaymentID != "00000000-0000-4000-8000-000000000002" || event.Amount != "350000.0000" || event.Currency != "IDR" {
		t.Fatal("external signature fixture for synthetic Rp350,000 rejected or decoded incorrectly")
	}
	now = now.Add(6 * time.Minute)
	if _, err = gateway.VerifyEvent(t.Context(), gateway.provider, header, []byte(payload)); err == nil {
		t.Fatal("stale notification accepted")
	}
}
