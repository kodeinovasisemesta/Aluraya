// Command integration-check inspects the local connector settings without
// starting the API, opening a database or contacting external services.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"aluraya/backend/internal/app"
)

func main() {
	env, set := os.LookupEnv("APP_ENV")
	if !set {
		env = "development"
	}
	env = strings.TrimSpace(env)
	switch env {
	case "development", "test", "staging", "production":
	default:
		fmt.Fprintln(os.Stderr, "APP_ENV tidak dikenali.")
		os.Exit(2)
	}
	report := app.InspectConnectorConfiguration(env)
	if err := json.NewEncoder(os.Stdout).Encode(report); err != nil || report.SATUSEHAT == "invalid_configuration" || report.Gateway == "invalid_configuration" {
		os.Exit(1)
	}
}
