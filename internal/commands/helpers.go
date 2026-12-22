package commands

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/kint-pro/kint-vault-cli/internal/config"
	"github.com/kint-pro/kint-vault-cli/internal/envfile"
	"github.com/kint-pro/kint-vault-cli/internal/output"
)

var stdinScanner = bufio.NewScanner(os.Stdin)

func exitWith(code int, msg string) {
	output.Err(msg)
	os.Exit(code)
}

func fatal(msg string) {
	exitWith(1, msg)
}

func loadConfig(envOverride string) *config.Config {
	cfg, err := config.LoadConfig(envOverride)
	if err != nil {
		fatal(err.Error())
	}
	root := vaultRoot()
	reportPendingRecipientChange(root)
	if err := guardEnvCollision(root, envName(cfg)); err != nil {
		fatal(err.Error())
	}
	return cfg
}

func envName(cfg *config.Config) string {
	if cfg.Env == "" {
		return "dev"
	}
	return cfg.Env
}

func guardEnvCollision(root, env string) error {
	if err := config.ValidateEnvName(env); err != nil {
		return err
	}
	selected := fmt.Sprintf(".env.%s.enc", env)
	encFiles, _, err := findAllEncFilesAnyEnv(root)
	if err != nil {
		return err
	}
	for _, path := range encFiles {
		if filepath.Base(path) == selected {
			return nil
		}
	}
	for _, path := range encFiles {
		other := envOfEncFile(filepath.Base(path))
		if other == env || !strings.EqualFold(other, env) {
			continue
		}
		return fmt.Errorf("environment %q differs from %q only by case, and %s already exists while %s does not. On a case-folding filesystem both names designate one file, so working under %q would overwrite the other environment.\nUse the environment that exists: re-run with --env %s",
			env, other, relativePath(root, path), selected, env, other)
	}
	return nil
}

func envOfEncFile(base string) string {
	return strings.TrimSuffix(strings.TrimPrefix(base, ".env."), ".enc")
}

func prompt(label, defaultVal string) string {
	suffix := ""
	if defaultVal != "" {
		suffix = fmt.Sprintf(" [%s]", defaultVal)
	}
	fmt.Printf("%s%s: ", label, suffix)
	stdinScanner.Scan()
	value := strings.TrimSpace(stdinScanner.Text())
	if value == "" && defaultVal != "" {
		return defaultVal
	}
	if value == "" {
		fatal(fmt.Sprintf("%s is required", label))
	}
	return value
}

func confirm(question string) bool {
	fmt.Printf("%s ", question)
	stdinScanner.Scan()
	return strings.ToLower(strings.TrimSpace(stdinScanner.Text())) == "y"
}

func formatDiff(local, remote map[string]string) string {
	allKeys := make(map[string]bool)
	for k := range local {
		allKeys[k] = true
	}
	for k := range remote {
		allKeys[k] = true
	}

	sorted := envfile.SortedKeys(mergeKeyMaps(local, remote))
	var lines []string
	for _, key := range sorted {
		lv, inLocal := local[key]
		rv, inRemote := remote[key]
		if inLocal && !inRemote {
			lines = append(lines, output.DiffLine("-", output.Red,
				fmt.Sprintf("%s=%s (local only)", key, lv)))
		} else if !inLocal && inRemote {
			lines = append(lines, output.DiffLine("+", output.Green,
				fmt.Sprintf("%s=%s (remote only)", key, rv)))
		} else if lv != rv {
			lines = append(lines, output.DiffLine("~", output.Yellow,
				fmt.Sprintf("%s: %s → %s", key, lv, rv)))
		}
	}
	if len(lines) == 0 {
		return "No differences"
	}
	return strings.Join(lines, "\n")
}

func mergeKeyMaps(a, b map[string]string) map[string]string {
	merged := make(map[string]string)
	for k, v := range a {
		merged[k] = v
	}
	for k, v := range b {
		merged[k] = v
	}
	return merged
}

// collectFiles walks root for files matching match, refusing to enter
// excluded directories (see envfile.IsExcludedDir). It also returns the
// relative paths of directories it declined to enter that are not silently
// excluded, so callers that scan for "all" files can tell the user what was
// left out instead of reporting completeness it did not check.
func collectFiles(root string, match func(base string) bool) ([]string, []string, error) {
	var results []string
	var skipped []string
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return fmt.Errorf("cannot read %s: %v", path, err)
		}
		if info.IsDir() {
			if path != root && envfile.IsExcludedDir(info.Name()) {
				if !envfile.IsSilentlyExcludedDir(info.Name()) {
					if rel, relErr := filepath.Rel(root, path); relErr == nil {
						skipped = append(skipped, rel)
					}
				}
				return filepath.SkipDir
			}
			return nil
		}
		if match(filepath.Base(path)) {
			results = append(results, path)
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	sort.Strings(results)
	sort.Strings(skipped)
	return results, skipped, nil
}

func reportSkippedDirs(skipped []string) {
	for _, dir := range skipped {
		output.Info(fmt.Sprintf("Did not look inside %s: it is a dot directory, which may hold its own vault state (a git worktree, an editor's cache). Pass its path directly if it should be included", dir))
	}
}

func findAllEncFilesRecursive(root, env string) ([]string, []string, error) {
	pattern := fmt.Sprintf(".env.%s.enc", env)
	return collectFiles(root, func(base string) bool { return base == pattern })
}

func findAllEnvFiles(root string) ([]string, []string, error) {
	return collectFiles(root, func(base string) bool { return base == ".env" })
}

func findAllEncFilesAnyEnv(root string) ([]string, []string, error) {
	return collectFiles(root, func(base string) bool {
		return strings.HasPrefix(base, ".env.") && strings.HasSuffix(base, ".enc")
	})
}

func vaultRoot() string {
	configPath, err := config.FindConfigPath()
	if err != nil {
		fatal(err.Error())
	}
	return filepath.Dir(configPath)
}

func encFilesForEnv(cfg *config.Config) (string, []string) {
	root := vaultRoot()
	envName := cfg.Env
	if envName == "" {
		envName = "dev"
	}
	encFiles, skipped, err := findAllEncFilesRecursive(root, envName)
	if err != nil {
		fatal(err.Error())
	}
	if len(encFiles) == 0 {
		fatal(fmt.Sprintf("No .env.%s.enc files found under %s", envName, root))
	}
	reportSkippedDirs(skipped)
	return root, encFiles
}
