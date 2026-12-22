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

type skippedDir struct {
	path       string
	nested     bool
	recipients []string
}

// collectFiles walks root for files matching match, refusing to enter
// excluded directories (see envfile.IsExcludedDir) and directories holding
// their own config, which belong to a separate recipient group. It also
// returns the directories it declined to enter that are not silently
// excluded, so callers that scan for "all" files can tell the user what was
// left out instead of reporting completeness it did not check.
func collectFiles(root string, match func(base string) bool) ([]string, []skippedDir, error) {
	var results []string
	var skipped []skippedDir
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return fmt.Errorf("cannot read %s: %v", path, err)
		}
		if !info.IsDir() {
			if match(filepath.Base(path)) {
				results = append(results, path)
			}
			return nil
		}
		if path == root {
			return nil
		}
		if envfile.IsExcludedDir(info.Name()) {
			if !envfile.IsSilentlyExcludedDir(info.Name()) {
				skipped = append(skipped, skippedDir{path: relativePath(root, path)})
			}
			return filepath.SkipDir
		}
		nestedConfig := filepath.Join(path, config.ConfigFile)
		info, err = os.Lstat(nestedConfig)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("cannot read %s: %v", nestedConfig, err)
		}
		// A planted empty file or symlink must not hide files from the parent's rotate and revocation.
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%s is not a regular file, so it cannot start a separate vault and the files below it belong to no vault. Replace it with a real config or remove it", nestedConfig)
		}
		nested, err := config.ReadConfigFile(nestedConfig)
		if err != nil {
			return fmt.Errorf("%s cannot be read as a config (%v), so the files below it belong to no vault. Fix it or remove it", nestedConfig, err)
		}
		if len(nested.Recipients) == 0 {
			return fmt.Errorf("%s lists no recipients, so it cannot start a separate vault and the files below it belong to no vault. Fix it or remove it", nestedConfig)
		}
		skipped = append(skipped, skippedDir{path: relativePath(root, path), nested: true, recipients: nested.Recipients})
		return filepath.SkipDir
	})
	if err != nil {
		return nil, nil, err
	}
	sort.Strings(results)
	sort.Slice(skipped, func(i, j int) bool { return skipped[i].path < skipped[j].path })
	return results, skipped, nil
}

func reportSkippedDirs(skipped []skippedDir) {
	for _, dir := range skipped {
		if dir.nested {
			output.Info(fmt.Sprintf("Did not look inside %s: it holds its own %s, so its files belong to that vault and its recipients. Run the command inside %s to act on them", dir.path, config.ConfigFile, dir.path))
			continue
		}
		output.Info(fmt.Sprintf("Did not look inside %s: it is a dot directory, which may hold its own vault state (a git worktree, an editor's cache). Pass its path directly if it should be included", dir.path))
	}
}

func findAllEncFilesRecursive(root, env string) ([]string, []skippedDir, error) {
	pattern := fmt.Sprintf(".env.%s.enc", env)
	return collectFiles(root, func(base string) bool { return base == pattern })
}

func findAllEnvFiles(root string) ([]string, []skippedDir, error) {
	return collectFiles(root, func(base string) bool { return base == ".env" })
}

func findAllEncFilesAnyEnv(root string) ([]string, []skippedDir, error) {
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
