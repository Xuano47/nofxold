package main

import (
	"bufio"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func prepareStandaloneWorkingDir() (createdEnv bool, envPath string, dir string, err error) {
	exePath, err := os.Executable()
	if err != nil {
		return false, "", "", fmt.Errorf("resolve executable path: %w", err)
	}
	if realPath, evalErr := filepath.EvalSymlinks(exePath); evalErr == nil {
		exePath = realPath
	}

	dir = filepath.Dir(exePath)
	if err := os.Chdir(dir); err != nil {
		return false, "", dir, fmt.Errorf("change working directory to %s: %w", dir, err)
	}

	createdEnv, envPath, err = ensureStandaloneEnvFile(dir)
	if err != nil {
		return false, envPath, dir, err
	}
	return createdEnv, envPath, dir, nil
}

func ensureStandaloneEnvFile(dir string) (created bool, envPath string, err error) {
	envPath = filepath.Join(dir, ".env")
	if _, statErr := os.Stat(envPath); statErr == nil {
		return false, envPath, nil
	} else if !os.IsNotExist(statErr) {
		return false, envPath, statErr
	}

	if os.Getenv("DATA_ENCRYPTION_KEY") != "" || os.Getenv("RSA_PRIVATE_KEY") != "" {
		return false, envPath, nil
	}

	jwtBytes := make([]byte, 32)
	if _, err := rand.Read(jwtBytes); err != nil {
		return false, envPath, fmt.Errorf("generate JWT_SECRET: %w", err)
	}
	jwtSecret := base64.StdEncoding.EncodeToString(jwtBytes)

	dataBytes := make([]byte, 32)
	if _, err := rand.Read(dataBytes); err != nil {
		return false, envPath, fmt.Errorf("generate DATA_ENCRYPTION_KEY: %w", err)
	}
	dataKey := base64.StdEncoding.EncodeToString(dataBytes)

	privKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return false, envPath, fmt.Errorf("generate RSA_PRIVATE_KEY: %w", err)
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(privKey),
	})
	rsaSingleLine := strings.ReplaceAll(strings.TrimSpace(string(pemBytes)), "\n", `\n`)

	content := fmt.Sprintf(`# ===========================================
# nofxold Auto-Generated Standalone Configuration
# Keep this file safe! Losing DATA_ENCRYPTION_KEY prevents decrypting saved API keys.
# ===========================================
API_SERVER_PORT=3000

REGISTRATION_ENABLED=true
MAX_USERS=10
EXPERIENCE_IMPROVEMENT=true

# Security keys
JWT_SECRET=%s
DATA_ENCRYPTION_KEY=%s
RSA_PRIVATE_KEY="%s"
TRANSPORT_ENCRYPTION=false

# SQLite storage
DB_TYPE=sqlite
DB_PATH=data/data.db
`, jwtSecret, dataKey, rsaSingleLine)

	if err := os.WriteFile(envPath, []byte(content), 0600); err != nil {
		return false, envPath, fmt.Errorf("write %s: %w", envPath, err)
	}
	return true, envPath, nil
}

type standaloneTrayOptions struct {
	URL               string
	WorkDir           string
	GetRunningTraders func() []string
	ExternalQuitCh    <-chan struct{}
}

func openBrowser(url string) {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("NOFX_NO_BROWSER"))) {
	case "1", "true", "yes":
		return
	}

	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}

func openPath(path string) {
	if strings.TrimSpace(path) == "" {
		return
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			cmd = exec.Command("explorer.exe", path)
		} else {
			cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", path)
		}
	case "darwin":
		cmd = exec.Command("open", path)
	default:
		cmd = exec.Command("xdg-open", path)
	}
	_ = cmd.Start()
}

func pauseBeforeExitOnWindows() {
	if !standaloneMode || runtime.GOOS != "windows" {
		return
	}
	if strings.EqualFold(strings.TrimSpace(os.Getenv("NOFX_NO_PAUSE")), "true") {
		return
	}
	fmt.Print("\nPress Enter to exit...")
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
}
