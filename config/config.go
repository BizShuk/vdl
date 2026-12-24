package config

import (
	"fmt"
	"os"
	"path/filepath"

	gosdkconfig "github.com/bizshuk/gosdk/v2/config"
)

const appName = "vdl"

func init() { gosdkconfig.SetAppName(appName) }

// Dir returns the application config directory path without touching the filesystem.
// It honors XDG_CONFIG_HOME when set, falling back to ~/.config/vdl.
func Dir() (string, error) {
	dir := gosdkconfig.GetAppConfigDir()
	if dir == "" {
		return "", fmt.Errorf("resolve config directory for %s", appName)
	}
	return dir, nil
}

// SecretsDir returns the credentials directory under Dir (gosdk config layout).
func SecretsDir() (string, error) {
	if _, err := Dir(); err != nil {
		return "", err
	}
	return gosdkconfig.GetAppSecretsDir(), nil
}

// EnsureDir returns the application config directory, creating it if absent.
func EnsureDir() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create config directory: %w", err)
	}
	return dir, nil
}

// EnsureOutputDir returns the absolute download directory, creating it if absent.
// An empty path selects ~/Downloads.
func EnsureOutputDir(path string) (string, error) {
	if path == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve home directory: %w", err)
		}
		path = filepath.Join(home, "Downloads")
	}
	dir, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("resolve output directory: %w", err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create output directory: %w", err)
	}
	return dir, nil
}
