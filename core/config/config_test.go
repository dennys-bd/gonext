package config

import (
	"encoding/json"
	"testing"
)

// TestConfig_JSONNames pins the contract between the gonext a project pins
// and the CLI installed on the machine: a name is never renamed.
func TestConfig_JSONNames(t *testing.T) {
	got, err := json.Marshal(Config{
		Database: "mysql",
		Resource: Resource{Auth: "public"},
		Doctor:   Doctor{Skip: []string{"database"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"database":"mysql","resource":{"auth":"public"},"doctor":{"skip":["database"]}}`; string(got) != want {
		t.Errorf("JSON = %s, want %s", got, want)
	}
}
