package main

import (
	"bunnytrade/crypto"
	"os"
	"path/filepath"
	"testing"

	"github.com/joho/godotenv"
)

func TestEnsureStandaloneEnvFile(t *testing.T) {
	t.Setenv("DATA_ENCRYPTION_KEY", "")
	t.Setenv("RSA_PRIVATE_KEY", "")
	t.Setenv("JWT_SECRET", "")

	dir := t.TempDir()
	created, envPath, err := ensureStandaloneEnvFile(dir)
	if err != nil {
		t.Fatalf("ensureStandaloneEnvFile failed: %v", err)
	}
	if !created {
		t.Fatalf("expected initial .env file to be created")
	}
	if envPath != filepath.Join(dir, ".env") {
		t.Fatalf("unexpected envPath: %s", envPath)
	}

	parsed, err := godotenv.Read(envPath)
	if err != nil {
		t.Fatalf("godotenv.Read failed: %v", err)
	}
	for _, key := range []string{"JWT_SECRET", "DATA_ENCRYPTION_KEY", "RSA_PRIVATE_KEY", "API_SERVER_PORT", "DB_TYPE", "DB_PATH"} {
		if parsed[key] == "" {
			t.Fatalf("expected non-empty %s in generated .env", key)
		}
	}
	if parsed["API_SERVER_PORT"] != "3000" {
		t.Fatalf("expected API_SERVER_PORT=3000, got %q", parsed["API_SERVER_PORT"])
	}

	t.Setenv("DATA_ENCRYPTION_KEY", parsed["DATA_ENCRYPTION_KEY"])
	t.Setenv("RSA_PRIVATE_KEY", parsed["RSA_PRIVATE_KEY"])
	if _, err := crypto.NewCryptoService(); err != nil {
		t.Fatalf("crypto.NewCryptoService failed with generated keys: %v", err)
	}

	beforeBytes, err := os.ReadFile(envPath)
	if err != nil {
		t.Fatalf("read .env: %v", err)
	}
	createdAgain, _, err := ensureStandaloneEnvFile(dir)
	if err != nil {
		t.Fatalf("second ensureStandaloneEnvFile failed: %v", err)
	}
	if createdAgain {
		t.Fatalf("expected existing .env not to be recreated")
	}
	afterBytes, err := os.ReadFile(envPath)
	if err != nil {
		t.Fatalf("re-read .env: %v", err)
	}
	if string(beforeBytes) != string(afterBytes) {
		t.Fatalf("expected existing .env content to remain untouched")
	}
}
