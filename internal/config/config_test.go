package config

import "testing"

func TestValidationRejectsMissingAuthorityConfiguration(t *testing.T) {
	c := Config{HTTPAddr: ":8080", CoreAddr: "core:9090", Origin: "http://localhost:8080", Secret: "short", Demo: true}
	if err := c.Validate("gateway"); err == nil {
		t.Fatal("short secret accepted")
	}
	c.Secret = "01234567890123456789012345678901"
	if err := c.Validate("gateway"); err != nil {
		t.Fatal(err)
	}
	if err := c.Validate("core"); err == nil {
		t.Fatal("core without PostgreSQL accepted")
	}
	c.DatabaseURL = "postgres://demo:demo@postgres:5432/watch_party_demo?sslmode=disable"
	c.OperatorKey = "test-operator-key"
	if err := c.Validate("core"); err != nil {
		t.Fatal(err)
	}
	c.Origin = "http://untrusted.example"
	if err := c.Validate("core"); err == nil {
		t.Fatal("remote demo origin accepted")
	}
}
