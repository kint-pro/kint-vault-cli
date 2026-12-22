package config

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

const ExitUpgradeRequired = 3

func UpgradeCommand() string {
	if runtime.GOOS == "windows" {
		return "irm https://raw.githubusercontent.com/kint-pro/kint-vault-cli/main/install.ps1 | iex"
	}
	if exe, err := os.Executable(); err == nil {
		if resolved, err := filepath.EvalSymlinks(exe); err == nil && strings.Contains(resolved, "/Cellar/") {
			return "brew upgrade kint-pro/tap/kint-vault"
		}
	}
	return "curl -sfL https://raw.githubusercontent.com/kint-pro/kint-vault-cli/main/install.sh | sh"
}

// RequireToolVersion refuses when the nearest config demands a newer tool than
// current. Development builds carry no release number and are never refused.
func RequireToolVersion(current string) error {
	configPath, err := FindConfigPath()
	if err != nil {
		return nil
	}
	data, err := os.ReadFile(configPath)
	if err != nil {
		return err
	}
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		// The command's own LoadConfig reports an unparseable config with its established message.
		return nil
	}
	if cfg.MinVersion == "" {
		return nil
	}
	required, ok := parseVersion(cfg.MinVersion)
	if !ok {
		return fmt.Errorf("min_version %q in %s is not a version of the form 1.2.3", cfg.MinVersion, configPath)
	}
	have, ok := parseVersion(current)
	if !ok || !less(have, required) {
		return nil
	}
	return fmt.Errorf("kint-vault %s is older than %s, which this repository requires (min_version in %s).\nInstall the latest version: %s\nIn CI, raise the pinned kint-vault version to %s or later",
		current, cfg.MinVersion, configPath, UpgradeCommand(), cfg.MinVersion)
}

func parseVersion(v string) ([3]int, bool) {
	var out [3]int
	parts := strings.Split(strings.TrimPrefix(v, "v"), ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

func less(a, b [3]int) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}
