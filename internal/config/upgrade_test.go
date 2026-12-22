package config

import (
	"os"
	"strings"
	"testing"
)

func inVaultWith(t *testing.T, content string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/"+ConfigFile, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
}

func TestRequireToolVersion(t *testing.T) {
	cases := []struct {
		name, config, current, wantErr string
	}{
		{"older patch refused", "min_version: 0.3.0\n", "0.2.9", "Install the latest version: "},
		{"older names CI pin", "min_version: 0.3.0\n", "0.1.5", "raise the pinned kint-vault version to 0.3.0"},
		{"equal accepted", "min_version: 0.3.0\n", "0.3.0", ""},
		{"compared as numbers", "min_version: 0.3.0\n", "0.10.0", ""},
		{"v prefix accepted", "min_version: v0.3.0\n", "0.3.1", ""},
		{"dev build never refused", "min_version: 0.3.0\n", "dev", ""},
		{"no minimum", "env: dev\n", "0.0.1", ""},
		{"malformed minimum fails loudly", "min_version: three\n", "0.3.0", "is not a version"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			inVaultWith(t, c.config)
			err := RequireToolVersion(c.current)
			if c.wantErr == "" {
				if err != nil {
					t.Fatalf("want no refusal, got %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("want an error containing %q, got %v", c.wantErr, err)
			}
		})
	}
}

func TestRequireToolVersionOutsideAVault(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := RequireToolVersion("0.0.1"); err != nil {
		t.Fatalf("without a config, init and help must keep working: %v", err)
	}
}
