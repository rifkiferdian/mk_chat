package config

import "testing"

func TestProductionRequiresStrongSessionSecret(t *testing.T) {
	c := Config{App: App{Name: "Company Chat", Address: ":8080", Environment: "production"}, Database: Database{Host: "localhost", Name: "company_chat", User: "root", QueryTimeout: 1}, Session: Session{Secret: "short"}}
	if err := c.Validate(); err == nil {
		t.Fatal("expected validation error")
	}
}

func TestBootstrapMustBeComplete(t *testing.T) {
	c := Config{App: App{Name: "Company Chat", Address: ":8080"}, Database: Database{Host: "localhost", Name: "company_chat", User: "root", QueryTimeout: 1}, Session: Session{Secret: "a-secret-with-more-than-32-characters"}, Bootstrap: Bootstrap{Email: "admin@example.com"}}
	if err := c.Validate(); err == nil {
		t.Fatal("expected incomplete bootstrap error")
	}
}
