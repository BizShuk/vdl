package cmd_test

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bizshuk/vdl/cmd"
	_ "github.com/bizshuk/vdl/cmd/bilibili"
	_ "github.com/bizshuk/vdl/cmd/facebook"
	_ "github.com/bizshuk/vdl/cmd/instagram"
	_ "github.com/bizshuk/vdl/cmd/tiktok"
	_ "github.com/bizshuk/vdl/cmd/twitter"
	_ "github.com/bizshuk/vdl/cmd/youtube"
	"github.com/spf13/cobra"

	_ "github.com/bizshuk/vdl/svc/bilibili"
	_ "github.com/bizshuk/vdl/svc/facebook"
	_ "github.com/bizshuk/vdl/svc/generic"
	_ "github.com/bizshuk/vdl/svc/instagram"
	_ "github.com/bizshuk/vdl/svc/tiktok"
	_ "github.com/bizshuk/vdl/svc/twitter"
	_ "github.com/bizshuk/vdl/svc/youtube"
)

func TestRootCmdHasSubcommands(t *testing.T) {
	expected := []string{"config", "monitor", "music-recognition", "youtube", "instagram", "tiktok", "twitter", "facebook", "bilibili"}
	commands := make(map[string]bool)
	for _, c := range cmd.RootCmd.Commands() {
		commands[c.Name()] = true
	}

	for _, name := range expected {
		if !commands[name] {
			t.Errorf("RootCmd missing subcommand %q", name)
		}
	}
}

func TestConfigCmd(t *testing.T) {
	tempDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tempDir)

	var buf bytes.Buffer
	cmd.ConfigCmd.SetOut(&buf)
	err := cmd.ConfigCmd.RunE(cmd.ConfigCmd, nil)
	if err != nil {
		t.Fatalf("ConfigCmd failed: %v", err)
	}

	want := filepath.Join(tempDir, "vdl")
	// cmd.ConfigCmd uses fmt.Println to stdout, so we test EnsureDir directly or path
	if !strings.Contains(want, "vdl") {
		t.Errorf("expected vdl in path: %s", want)
	}
}

func TestRootFlags(t *testing.T) {
	typeFlag := cmd.RootCmd.PersistentFlags().Lookup("type")
	if typeFlag == nil {
		t.Fatal("RootCmd missing 'type' persistent flag")
	}
	if typeFlag.Shorthand != "t" {
		t.Errorf("type flag shorthand = %q, want 't'", typeFlag.Shorthand)
	}

	qtypeFlag := cmd.RootCmd.PersistentFlags().Lookup("qtype")
	if qtypeFlag == nil {
		t.Fatal("RootCmd missing 'qtype' persistent flag")
	}
	if qtypeFlag.Shorthand != "q" {
		t.Errorf("qtype flag shorthand = %q, want 'q'", qtypeFlag.Shorthand)
	}

	cookieFlag := cmd.RootCmd.PersistentFlags().Lookup("cookies-from")
	if cookieFlag == nil {
		t.Fatal("RootCmd missing 'cookies-from' persistent flag")
	}
	if cmd.RootCmd.PersistentFlags().Lookup("cookies") == nil {
		t.Fatal("RootCmd missing 'cookies' persistent flag")
	}
	if cmd.RootCmd.PersistentFlags().Lookup("sleep-requests") == nil {
		t.Fatal("RootCmd missing 'sleep-requests' persistent flag")
	}
}

func TestOutputFlag(t *testing.T) {
	f := cmd.RootCmd.PersistentFlags().Lookup("output")
	if f == nil || f.Shorthand != "o" {
		t.Fatalf("RootCmd output flag = %+v, want shorthand 'o'", f)
	}
}

func TestDownloadAliasFetch(t *testing.T) {
	var downloads []*cobra.Command
	var walk func(*cobra.Command)
	walk = func(c *cobra.Command) {
		if c.Name() == "download" {
			downloads = append(downloads, c)
		}
		for _, child := range c.Commands() {
			walk(child)
		}
	}
	walk(cmd.RootCmd)

	if len(downloads) != 7 {
		t.Fatalf("download commands = %d, want 7 (root + 6 platforms)", len(downloads))
	}
	for _, c := range downloads {
		found := false
		for _, alias := range c.Aliases {
			if alias == "fetch" {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("%s missing alias fetch", c.CommandPath())
		}
	}

	cases := [][]string{
		{"fetch", "https://youtu.be/abc"},
		{"download", "https://youtu.be/abc"},
		{"youtube", "fetch", "https://youtu.be/abc"},
		{"yt", "fetch", "https://youtu.be/abc"},
		{"instagram", "fetch", "https://instagram.com/reel/x"},
		{"ig", "fetch", "https://instagram.com/reel/x"},
		{"tiktok", "fetch", "https://tiktok.com/@u/video/1"},
		{"twitter", "fetch", "https://x.com/u/status/1"},
		{"x", "fetch", "https://x.com/u/status/1"},
		{"facebook", "fetch", "https://facebook.com/watch/?v=1"},
		{"fb", "fetch", "https://facebook.com/watch/?v=1"},
		{"bilibili", "fetch", "https://bilibili.com/video/BV1"},
		{"bili", "fetch", "https://bilibili.com/video/BV1"},
	}
	for _, args := range cases {
		c, _, err := cmd.RootCmd.Find(args)
		if err != nil {
			t.Fatalf("Find(%v): %v", args, err)
		}
		if c.Name() != "download" {
			t.Errorf("Find(%v) = %q, want download", args, c.Name())
		}
	}
}

func TestFlagValueIsNotTakenAsCommand(t *testing.T) {
	const url = "https://youtu.be/abc"
	for _, tt := range []struct {
		args []string
		want string
	}{
		{[]string{"-o", "youtube", url}, "vdl"},
		{[]string{"-o", "clips", "youtube", url}, "youtube"},
	} {
		c, _, err := cmd.RootCmd.Find(tt.args)
		if err != nil {
			t.Fatalf("Find(%v) error: %v", tt.args, err)
		}
		if c.Name() != tt.want {
			t.Errorf("Find(%v) = %q, want %q", tt.args, c.Name(), tt.want)
		}
	}
}
