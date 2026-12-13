package dotenv

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoad_DefaultMissingIsSilent(t *testing.T) {
	dir := t.TempDir()
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(origWD) }()

	t.Setenv("BUNNY_ENV_FILE", "")
	if err := Load(""); err != nil {
		t.Fatalf("expected nil when default .env is missing, got %v", err)
	}
}

func TestLoad_ExplicitAndEnvFileMissingErrors(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.env")
	if err := Load(missing); err == nil {
		t.Fatalf("expected error when explicit .env path is missing")
	}

	t.Setenv("BUNNY_ENV_FILE", missing)
	if err := Load(""); err == nil {
		t.Fatalf("expected error when BUNNY_ENV_FILE points to missing file")
	}
}

func TestLoad_ParsesFormattingAndPreservesExistingEnv(t *testing.T) {
	dir := t.TempDir()
	envPath := filepath.Join(dir, ".env")
	content := "\uFEFF# comment line\n" +
		"\n" +
		"export BUNNY_TEST_KEY=from_export\n" +
		"BUNNY_TEST_QUOTED=\"quoted_val\"\n" +
		"BUNNY_TEST_SINGLE='single_val'\n" +
		"BUNNY_TEST_HASH=pass#with#hash\n" +
		"BUNNY_TEST_EXISTING=from_file\n"
	if err := os.WriteFile(envPath, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("BUNNY_TEST_KEY", "")
	t.Setenv("BUNNY_TEST_QUOTED", "")
	t.Setenv("BUNNY_TEST_SINGLE", "")
	t.Setenv("BUNNY_TEST_HASH", "")
	t.Setenv("BUNNY_TEST_EXISTING", "already_set")

	if err := Load(envPath); err != nil {
		t.Fatalf("unexpected error loading %s: %v", envPath, err)
	}

	if got := os.Getenv("BUNNY_TEST_KEY"); got != "from_export" {
		t.Fatalf("BUNNY_TEST_KEY = %q, want from_export", got)
	}
	if got := os.Getenv("BUNNY_TEST_QUOTED"); got != "quoted_val" {
		t.Fatalf("BUNNY_TEST_QUOTED = %q, want quoted_val", got)
	}
	if got := os.Getenv("BUNNY_TEST_SINGLE"); got != "single_val" {
		t.Fatalf("BUNNY_TEST_SINGLE = %q, want single_val", got)
	}
	if got := os.Getenv("BUNNY_TEST_HASH"); got != "pass#with#hash" {
		t.Fatalf("BUNNY_TEST_HASH = %q, want pass#with#hash", got)
	}
	if got := os.Getenv("BUNNY_TEST_EXISTING"); got != "already_set" {
		t.Fatalf("expected existing env var to take precedence, got %q", got)
	}
}
