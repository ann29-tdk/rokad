package postgres

import "testing"

func TestHostedAddresses(t *testing.T) {
	for address, want := range map[string]string{
		"postgresql://u:p%40ss@ep-cool-1-pooler.ap-southeast-1.aws.neon.tech/neondb?sslmode=require&channel_binding=require": "postgresql://u:p%40ss@ep-cool-1-pooler.ap-southeast-1.aws.neon.tech/neondb?binary_parameters=yes&sslmode=require",
		"postgres://u:p@db/rokad":                      "postgres://u:p@db/rokad?binary_parameters=yes",
		"postgres://u:p@db/rokad?binary_parameters=no": "postgres://u:p@db/rokad?binary_parameters=no",
	} {
		if got, err := suited(address); err != nil || got != want {
			t.Errorf("%s became %s, %v", address, got, err)
		}
	}
	if _, err := Open("postgres://u:p@db:port/x"); err == nil {
		t.Error("a bad port was accepted")
	}
}
