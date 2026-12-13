package dotenv

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

// Load populates process environment variables from a .env file without
// overwriting already-set environment variables.
//
// Resolution order:
//  1. explicitPath (error if missing/unreadable)
//  2. BUNNY_ENV_FILE environment variable (error if missing/unreadable)
//  3. ".env" in the current working directory (silently ignored if absent)
func Load(explicitPath string) error {
	path := strings.TrimSpace(explicitPath)
	strict := path != ""
	if !strict {
		if envPath := strings.TrimSpace(os.Getenv("BUNNY_ENV_FILE")); envPath != "" {
			path = envPath
			strict = true
		} else {
			path = ".env"
		}
	}

	f, err := os.Open(path)
	if err != nil {
		if !strict && os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("failed to load env file %s: %w", path, err)
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	firstLine := true
	for scanner.Scan() {
		line := scanner.Text()
		if firstLine {
			line = strings.TrimPrefix(line, "\uFEFF")
			firstLine = false
		}
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "export ") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
		}
		idx := strings.IndexByte(line, '=')
		if idx <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:idx])
		if key == "" {
			continue
		}
		val := strings.TrimSpace(line[idx+1:])
		if len(val) >= 2 {
			if (val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'') {
				val = val[1 : len(val)-1]
			}
		}
		if strings.TrimSpace(os.Getenv(key)) == "" {
			_ = os.Setenv(key, val)
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("failed to read env file %s: %w", path, err)
	}
	return nil
}
