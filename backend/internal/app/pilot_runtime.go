package app

import (
	"aluraya/backend/internal/modules/governance"
	"context"
	"gorm.io/gorm"
)

// Pilot runtime facts come from this process and the database, never from a
// request body or an uploaded engineering report. A configured generic gateway
// does not prove onboarding or delivery to a production payment vendor.
func pilotRuntimeFacts(ctx context.Context, tx *gorm.DB, environment string, paymentConfigured, sandboxEncounterConfigured bool) (governance.PilotRuntimeFacts, error) {
	facts := governance.PilotRuntimeFacts{Environment: environment, RequiredSchemaVersion: RequiredSchemaVersion}
	var schema struct {
		Applied int64
		Maximum int64
	}
	if e := tx.WithContext(ctx).Raw("SELECT count(*) FILTER (WHERE version BETWEEN 1 AND ?) AS applied, COALESCE(max(version),0) AS maximum FROM platform.schema_migrations", RequiredSchemaVersion).Scan(&schema).Error; e != nil {
		return facts, e
	}
	facts.SchemaVersion = schema.Maximum
	facts.Ready = schema.Applied == RequiredSchemaVersion
	facts.Integrations = []governance.PilotIntegrationFact{}
	for _, code := range []string{"vclaim", "eklaim", "satusehat", "pacs", "payment_gateway"} {
		configured := (code == "payment_gateway" && paymentConfigured) || (code == "satusehat" && sandboxEncounterConfigured)
		facts.Integrations = append(facts.Integrations, pilotConnectorFact(code, configured))
	}
	return facts, nil
}

func pilotConnectorFact(code string, configured bool) governance.PilotIntegrationFact {
	status := "not_configured"
	if configured {
		if code == "satusehat" {
			status = "sandbox_configured"
		} else {
			status = "configured_unverified"
		}
	}
	return governance.PilotIntegrationFact{Code: code, Configured: configured, Status: status}
}
