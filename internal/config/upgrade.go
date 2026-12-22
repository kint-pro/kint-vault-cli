package config

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

const ExitUpgradeRequired = 3

type UpgradeRequired struct {
	Message string
}

func (e *UpgradeRequired) Error() string { return e.Message }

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

// RequireToolVersion returns *UpgradeRequired when the nearest config demands
// a newer tool than current, and a plain error when min_version is unusable.
// Development builds carry no release number and are never refused.
func RequireToolVersion(current string) error {
	configPath, err := FindConfigPath()
	if err != nil {
		return nil
	}
	cfg, err := ReadConfigFile(configPath)
	if err != nil {
		// The command's own LoadConfig reports an unreadable config with its established message.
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
	return &UpgradeRequired{Message: fmt.Sprintf("kint-vault %s is older than %s, which this repository requires (min_version in %s).\nInstall the latest version: %s\nIn CI, raise the pinned kint-vault version to %s or later",
		current, cfg.MinVersion, configPath, UpgradeCommand(), cfg.MinVersion)}
}

type version struct {
	core       [3]int
	prerelease bool
}

func parseVersion(v string) (version, bool) {
	var out version
	v = strings.TrimPrefix(v, "v")
	if i := strings.IndexAny(v, "+"); i >= 0 {
		v = v[:i]
	}
	if i := strings.IndexAny(v, "-"); i >= 0 {
		v, out.prerelease = v[:i], true
	}
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out.core[i] = n
	}
	return out, true
}

// less follows semver precedence: a prerelease sorts below its release.
func less(a, b version) bool {
	for i := range a.core {
		if a.core[i] != b.core[i] {
			return a.core[i] < b.core[i]
		}
	}
	return a.prerelease && !b.prerelease
}
