package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDotEnv(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	contents := "# config\n\nDOTENV_TEST_FROM_FILE=file value\nDOTENV_TEST_EXISTING=from file\nDOTENV_TEST_QUOTED=\"quoted value\"\nDOTENV_TEST_SINGLE='single quoted value'\nDOTENV_TEST_EQUALS=first=second\n"
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DOTENV_TEST_EXISTING", "from environment")

	if err := loadDotEnv(path); err != nil {
		t.Fatal(err)
	}

	checks := map[string]string{
		"DOTENV_TEST_FROM_FILE": "file value",
		"DOTENV_TEST_EXISTING":  "from environment",
		"DOTENV_TEST_QUOTED":    "quoted value",
		"DOTENV_TEST_SINGLE":    "single quoted value",
		"DOTENV_TEST_EQUALS":    "first=second",
	}
	for key, want := range checks {
		if got := os.Getenv(key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}

func TestLoadDotEnvMissingFile(t *testing.T) {
	if err := loadDotEnv(filepath.Join(t.TempDir(), ".env")); err != nil {
		t.Fatalf("missing .env file returned an error: %v", err)
	}
}

func TestLoadDotEnvMalformedLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte("not-a-setting\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := loadDotEnv(path); err == nil {
		t.Fatal("expected an error for a malformed line")
	}
}
