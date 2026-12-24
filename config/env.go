package config

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
)

// GetSetting resolves a configuration value by key.
// OS environment variables take precedence, followed by .env files in the
// current working directory and the vdl config directory (~/.config/vdl).
func GetSetting(key string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}

	var candidates []string
	candidates = append(candidates, ".env.local", ".env")
	if dir, err := Dir(); err == nil {
		candidates = append(candidates,
			filepath.Join(dir, ".env.local"),
			filepath.Join(dir, ".env"),
		)
	}

	for _, path := range candidates {
		values := parseDotEnv(path)
		if v := strings.TrimSpace(values[key]); v != "" {
			return v
		}
	}
	return ""
}

func parseDotEnv(path string) map[string]string {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()

	out := make(map[string]string)
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if len(v) >= 2 {
			if (v[0] == '"' && v[len(v)-1] == '"') || (v[0] == '\'' && v[len(v)-1] == '\'') {
				v = v[1 : len(v)-1]
			}
		}
		if k != "" {
			out[k] = v
		}
	}
	return out
}
