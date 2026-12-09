package config

import (
	"strings"
	"testing"
)

func loadTest(values map[string]string) (Config, error) {
	return FromLookup(func(k string) (string, bool) { v, ok := values[k]; return v, ok })
}
func TestConfigDefaults(t *testing.T) {
	c, err := loadTest(map[string]string{"DATABASE_URL": "postgres://runtime:secret@localhost:5432/aluraya?sslmode=disable"})
	if err != nil {
		t.Fatal(err)
	}
	if c.HTTPAddr != ":8080" || c.Environment != "development" || c.MigrationsDir != "../migrations" {
		t.Fatalf("unexpected defaults: env=%s addr=%s", c.Environment, c.HTTPAddr)
	}
}
func TestInvalidConfigDoesNotEchoSecrets(t *testing.T) {
	for _, values := range []map[string]string{
		{},
		{"DATABASE_URL": "postgres://runtime:never-echo-this@localhost"},
		{"DATABASE_URL": "postgres://runtime:never-echo-this@localhost/aluraya", "HTTP_ADDR": ":99999"},
		{"DATABASE_URL": "postgres://runtime:never-echo-this@localhost/aluraya", "APP_ENV": "production"},
		{"DATABASE_URL": "postgres://runtime:never-echo-this@localhost/aluraya", "WORKER_INTERVAL": "-1s"},
	} {
		_, err := loadTest(values)
		if err == nil {
			t.Fatal("expected invalid config")
		}
		if strings.Contains(err.Error(), "never-echo-this") {
			t.Fatal("error leaked credential")
		}
	}
}
func TestProductionRequiresVerifiedTLS(t *testing.T) {
	_, err := loadTest(map[string]string{"APP_ENV": "production", "DATABASE_URL": "postgres://runtime:secret@db/aluraya?sslmode=verify-full"})
	if err != nil {
		t.Fatal(err)
	}
}
