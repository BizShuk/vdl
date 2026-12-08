package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDirRespectsXDG(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/tmp/xdg-test")
	got, err := Dir()
	if err != nil {
		t.Fatalf("Dir() error: %v", err)
	}
	want := filepath.Join("/tmp/xdg-test", "vdl")
	if got != want {
		t.Errorf("Dir() = %q, want %q", got, want)
	}
}

func TestDirFallsBackToHome(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "")
	got, err := Dir()
	if err != nil {
		t.Fatalf("Dir() error: %v", err)
	}
	home, _ := os.UserHomeDir()
	want := filepath.Join(home, ".config", "vdl")
	if got != want {
		t.Errorf("Dir() = %q, want %q", got, want)
	}
}

func TestEnsureOutputDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	work := t.TempDir()
	t.Chdir(work)
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	for path, want := range map[string]string{
		"":                              filepath.Join(home, "Downloads"),
		filepath.Join("clips", "new"):   filepath.Join(cwd, "clips", "new"),
		filepath.Join(home, "explicit"): filepath.Join(home, "explicit"),
	} {
		got, err := EnsureOutputDir(path)
		if err != nil {
			t.Fatalf("EnsureOutputDir(%q) error: %v", path, err)
		}
		if got != want {
			t.Errorf("EnsureOutputDir(%q) = %q, want %q", path, got, want)
		}
		if info, err := os.Stat(got); err != nil || !info.IsDir() {
			t.Errorf("%q was not created as a directory", got)
		}
	}
}

func TestGetSettingEnvAndDotEnv(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmp)
	t.Setenv("ACOUSTID_API_KEY", "")
	t.Setenv("AUDD_API_TOKEN", "")

	cfgDir, err := EnsureDir()
	if err != nil {
		t.Fatalf("EnsureDir() error: %v", err)
	}
	envContent := "# comment\nACOUSTID_API_KEY=\"from-dotenv\"\nexport AUDD_API_TOKEN='tok123'\n"
	if err := os.WriteFile(filepath.Join(cfgDir, ".env"), []byte(envContent), 0o600); err != nil {
		t.Fatalf("write .env: %v", err)
	}

	if got := GetSetting("ACOUSTID_API_KEY"); got != "from-dotenv" {
		t.Errorf("GetSetting(ACOUSTID_API_KEY) = %q, want %q", got, "from-dotenv")
	}
	if got := GetSetting("AUDD_API_TOKEN"); got != "tok123" {
		t.Errorf("GetSetting(AUDD_API_TOKEN) = %q, want %q", got, "tok123")
	}

	// OS env overrides .env
	t.Setenv("ACOUSTID_API_KEY", "from-os-env")
	if got := GetSetting("ACOUSTID_API_KEY"); got != "from-os-env" {
		t.Errorf("GetSetting(ACOUSTID_API_KEY) with env = %q, want %q", got, "from-os-env")
	}
}
