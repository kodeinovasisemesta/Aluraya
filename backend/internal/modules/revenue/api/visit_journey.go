package api

// VisitChargeRef is an internal owner proof of the service-to-charge link.
// These IDs are not part of the public patient journey.
type VisitChargeRef struct {
	SourceDomain string
	SourceKey    string
	ChargeID     string
}
