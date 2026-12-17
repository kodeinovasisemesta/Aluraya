package revenue

import (
	"testing"
	"time"
)

func TestBPJSManualProfile(t *testing.T) {
	base := ClaimProfileInput{
		Code: "SYN_BPJS", Name: "Profil sintetis", PayerKind: "bpjs",
		SchemaVersion: "test", GrouperVersion: "test",
		VClaimAdapter: "manual_reference", EKlaimAdapter: "manual_handoff", ManualTransport: "manual_handoff",
		RequiredDocuments: []string{"clinical_summary", "service_detail", "payer_authorization"},
		Instructions:      "Dokumen latihan lokal",
	}
	if err := base.validate(); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*ClaimProfileInput){
		"vclaim":          func(p *ClaimProfileInput) { p.VClaimAdapter = "vclaim_live" },
		"eklaim":          func(p *ClaimProfileInput) { p.EKlaimAdapter = "automatic" },
		"channel":         func(p *ClaimProfileInput) { p.ManualTransport = "api" },
		"missing summary": func(p *ClaimProfileInput) { p.RequiredDocuments = []string{"payer_authorization", "service_detail"} },
		"missing service": func(p *ClaimProfileInput) { p.RequiredDocuments = []string{"payer_authorization", "clinical_summary"} },
		"duplicate": func(p *ClaimProfileInput) {
			p.RequiredDocuments = []string{"clinical_summary", "service_detail", "service_detail"}
		},
	} {
		p := base
		mutate(&p)
		if p.validate() == nil {
			t.Errorf("%s: invalid manual profile accepted", name)
		}
	}
}

func TestBPJSManualHandoff(t *testing.T) {
	now := time.Date(2026, 12, 1, 7, 0, 0, 0, time.UTC)
	created := now.Add(-time.Hour)
	profile := ClaimProfile{PayerKind: "bpjs", VClaimAdapter: "manual_reference", EKlaimAdapter: "manual_handoff", ManualTransport: "manual_handoff"}
	for _, channel := range []string{"manual_portal", "manual_file"} {
		input := ClaimHandoffInput{Channel: channel, ExternalReference: "SYN_LOCAL_ONLY", SentAt: now}
		if err := input.validateTransport(profile, created, now); err != nil {
			t.Fatal(err)
		}
		disabled := profile
		disabled.EKlaimAdapter = "disabled"
		if input.validateTransport(disabled, created, now) == nil {
			t.Error("VClaim reference substituted for E-Klaim")
		}
	}
	for _, invalid := range []ClaimHandoffInput{
		{Channel: "api", ExternalReference: "SYN", SentAt: now},
		{Channel: "manual_file", SentAt: now},
		{Channel: "manual_portal", ExternalReference: "SYN", SentAt: now.Add(time.Second)},
		{Channel: "manual_portal", ExternalReference: "SYN", SentAt: created.Add(-time.Second)},
	} {
		if invalid.validateTransport(profile, created, now) == nil {
			t.Error("invalid manual claim handoff accepted")
		}
	}
}
