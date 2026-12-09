package app

import (
	"aluraya/backend/internal/modules/revenue"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const gatewayTimeHeader = "X-Aluraya-Gateway-Time"
const gatewaySignatureHeader = "X-Aluraya-Gateway-Signature"

type signedBillingGateway struct {
	origin         *url.URL
	checkoutOrigin string
	provider       string
	secret         []byte
	client         *http.Client
	now            func() time.Time
}
type gatewayEnvelope struct {
	Provider   string `json:"provider"`
	Operation  string `json:"operation"`
	PaymentID  string `json:"payment_id"`
	RefundID   string `json:"refund_id,omitempty"`
	RequestKey string `json:"request_key"`
	Amount     string `json:"amount"`
	Currency   string `json:"currency"`
	revenue.BillingGatewayResult
}

func gatewayMAC(secret []byte, purpose, stamp, binding string, body []byte) string {
	h := hmac.New(sha256.New, secret)
	_, _ = h.Write([]byte("ALURAYA_GATEWAY_V1\n" + purpose + "\n" + stamp + "\n" + binding + "\n"))
	_, _ = h.Write(body)
	return hex.EncodeToString(h.Sum(nil))
}
func (g *signedBillingGateway) verify(purpose, binding string, headers http.Header, body []byte) error {
	stamp := headers.Get(gatewayTimeHeader)
	seconds, e := strconv.ParseInt(stamp, 10, 64)
	if e != nil || seconds < 1 {
		return errors.New("gateway authentication unavailable")
	}
	delta := g.now().Sub(time.Unix(seconds, 0))
	if delta > 5*time.Minute || delta < -5*time.Minute {
		return errors.New("gateway authentication expired")
	}
	signature, e := hex.DecodeString(headers.Get(gatewaySignatureHeader))
	if e != nil || len(signature) != sha256.Size {
		return errors.New("gateway authentication unavailable")
	}
	expected, _ := hex.DecodeString(gatewayMAC(g.secret, purpose, stamp, binding, body))
	if !hmac.Equal(signature, expected) {
		return errors.New("gateway authentication unavailable")
	}
	return nil
}
func gatewayOrigin(value, environment string) (*url.URL, error) {
	u, e := url.Parse(value)
	if e != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return nil, errors.New("gateway must use a configured origin")
	}
	local := u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost" || u.Hostname() == "::1"
	if u.Scheme != "https" && !(u.Scheme == "http" && local && (environment == "test" || environment == "development")) {
		return nil, errors.New("gateway requires HTTPS outside local development/test")
	}
	u.Path = ""
	return u, nil
}
func billingGatewayFromEnv(environment string) (*signedBillingGateway, error) {
	driver := os.Getenv("PAYMENT_GATEWAY_DRIVER")
	if driver == "" || driver == "disabled" {
		return nil, nil
	}
	if driver != "signed_gateway_v1" {
		return nil, errors.New("configured payment gateway driver is unsupported")
	}
	u, e := gatewayOrigin(os.Getenv("PAYMENT_GATEWAY_URL"), environment)
	if e != nil {
		return nil, e
	}
	provider := os.Getenv("PAYMENT_GATEWAY_PROVIDER")
	if !regexp.MustCompile(`^[a-z][a-z0-9_-]{1,63}$`).MatchString(provider) {
		return nil, errors.New("payment gateway provider identifier is required")
	}
	secret, e := base64.StdEncoding.DecodeString(os.Getenv("PAYMENT_GATEWAY_SECRET"))
	if e != nil || len(secret) < 32 || len(secret) > 64 {
		return nil, errors.New("payment gateway requires a 32-64 byte base64 signing secret")
	}
	checkout := u.String()
	if v := os.Getenv("PAYMENT_CHECKOUT_ORIGIN"); v != "" {
		c, e := gatewayOrigin(v, environment)
		if e != nil {
			return nil, e
		}
		checkout = c.String()
	}
	timeout := 5 * time.Second
	if v := os.Getenv("PAYMENT_GATEWAY_TIMEOUT"); v != "" {
		timeout, e = time.ParseDuration(v)
		if e != nil || timeout < 100*time.Millisecond || timeout > 15*time.Second {
			return nil, errors.New("payment gateway timeout must be bounded between100ms and15s")
		}
	}
	return &signedBillingGateway{origin: u, checkoutOrigin: checkout, provider: provider, secret: secret, client: &http.Client{Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, now: func() time.Time { return time.Now().UTC() }}, nil
}

func (g *signedBillingGateway) exchange(ctx context.Context, path string, in revenue.BillingGatewayRequest, externalID string) (revenue.BillingGatewayResult, error) {
	var result revenue.BillingGatewayResult
	if g == nil || g.origin == nil || len(g.secret) < 32 {
		return result, errors.New("payment gateway is not configured")
	}
	payload := struct {
		revenue.BillingGatewayRequest
		ExternalID string `json:"external_id,omitempty"`
	}{in, externalID}
	body, e := json.Marshal(payload)
	if e != nil {
		return result, e
	}
	target := *g.origin
	target.Path = path
	binding := "POST " + path + " " + in.RequestKey
	req, e := http.NewRequestWithContext(ctx, http.MethodPost, target.String(), bytes.NewReader(body))
	if e != nil {
		return result, e
	}
	stamp := strconv.FormatInt(g.now().Unix(), 10)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", in.RequestKey)
	req.Header.Set("X-Aluraya-Gateway-Version", "1")
	req.Header.Set(gatewayTimeHeader, stamp)
	req.Header.Set(gatewaySignatureHeader, gatewayMAC(g.secret, "request", stamp, binding, body))
	res, e := g.client.Do(req)
	if e != nil {
		return result, errors.New("gateway outcome unknown; reconcile source request")
	}
	defer res.Body.Close()
	data, e := io.ReadAll(io.LimitReader(res.Body, 128*1024+1))
	if e != nil || len(data) > 128*1024 || res.StatusCode != http.StatusOK {
		return result, errors.New("gateway outcome unknown; response not authoritative")
	}
	if e = g.verify("response", binding, res.Header, data); e != nil {
		return result, e
	}
	var value gatewayEnvelope
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if d.Decode(&value) != nil || !errors.Is(d.Decode(new(any)), io.EOF) {
		return result, errors.New("gateway response contract invalid")
	}
	if value.Provider != g.provider || value.Operation != in.Operation || value.RequestKey != in.RequestKey || value.PaymentID != in.PaymentID || value.RefundID != in.RefundID || value.Amount != in.Amount || value.Currency != in.Currency {
		return result, errors.New("gateway response differs from payment source")
	}
	if value.Status != "pending" && value.Status != "unknown" && value.Status != "confirmed" && value.Status != "failed" {
		return result, errors.New("gateway response status invalid")
	}
	if value.OccurredAt.IsZero() || value.OccurredAt.After(g.now().Add(5*time.Minute)) || len(value.ExternalID) > 200 || len(value.EvidenceRef) > 500 {
		return result, errors.New("gateway response evidence invalid")
	}
	if (value.Status == "confirmed" || value.Status == "failed") && (len(strings.TrimSpace(value.EvidenceRef)) < 3 || value.ExternalID == "") {
		return result, errors.New("gateway final response requires authoritative evidence")
	}
	if value.CheckoutURL != "" {
		u, e := url.Parse(value.CheckoutURL)
		if e != nil || u.User != nil || u.Host == "" || u.Scheme+"://"+u.Host != g.checkoutOrigin {
			return result, errors.New("gateway checkout origin is not approved")
		}
	}
	return value.BillingGatewayResult, nil
}
func (g *signedBillingGateway) Create(ctx context.Context, in revenue.BillingGatewayRequest) (revenue.BillingGatewayResult, error) {
	if in.Operation != "payment" {
		return revenue.BillingGatewayResult{}, errors.New("gateway payment operation required")
	}
	return g.exchange(ctx, "/v1/payments", in, "")
}
func (g *signedBillingGateway) Refund(ctx context.Context, in revenue.BillingGatewayRequest, externalID string) (revenue.BillingGatewayResult, error) {
	if in.Operation != "refund" || externalID == "" {
		return revenue.BillingGatewayResult{}, errors.New("gateway original payment reference required")
	}
	return g.exchange(ctx, "/v1/refunds", in, externalID)
}
func (g *signedBillingGateway) Lookup(ctx context.Context, in revenue.BillingGatewayRequest, externalID string) (revenue.BillingGatewayResult, error) {
	if in.Operation != "payment" && in.Operation != "refund" {
		return revenue.BillingGatewayResult{}, errors.New("gateway lookup operation invalid")
	}
	return g.exchange(ctx, "/v1/lookup", in, externalID)
}
func (g *signedBillingGateway) VerifyEvent(_ context.Context, provider string, headers http.Header, body []byte) (revenue.BillingProviderEvent, error) {
	var event revenue.BillingProviderEvent
	if g == nil || provider != g.provider || len(body) > 128*1024 {
		return event, errors.New("payment event adapter is not configured")
	}
	if e := g.verify("callback", provider, headers, body); e != nil {
		return event, e
	}
	d := json.NewDecoder(bytes.NewReader(body))
	d.DisallowUnknownFields()
	if d.Decode(&event) != nil || !errors.Is(d.Decode(new(any)), io.EOF) {
		return event, errors.New("payment event contract invalid")
	}
	if event.Kind != "payment" && event.Kind != "refund" {
		return event, errors.New("payment event kind invalid")
	}
	return event, nil
}
