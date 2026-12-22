package commands

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/kint-pro/kint-vault-cli/internal/config"
	"github.com/kint-pro/kint-vault-cli/internal/output"
	"github.com/kint-pro/kint-vault-cli/internal/vault"
	"gopkg.in/yaml.v3"
)

const stagingDirName = ".kint-vault-staging"

type pendingChange struct {
	Operation  string   `yaml:"operation"`
	Completing string   `yaml:"completing"`
	Replaced   []string `yaml:"replaced"`
	Remaining  []string `yaml:"remaining"`
}

// Every field of the marker is printed to the terminal, and the file can be
// edited by anything running as the user, so only shapes this tool writes pass.
var markerPathRe = regexp.MustCompile(`^[A-Za-z0-9._/\\-]+\.enc$`)

var completingRe = regexp.MustCompile(`^kint-vault (add|remove)-recipient (age1[0-9a-z]+)$`)

var operationPrefix = map[string]string{"add": "The grant of ", "remove": "The revocation of "}

func (c *pendingChange) validate() error {
	m := completingRe.FindStringSubmatch(c.Completing)
	if m == nil {
		return fmt.Errorf("its completing command %q is not one this tool writes", c.Completing)
	}
	if err := vault.ValidateRecipients([]string{m[2]}); err != nil {
		return err
	}
	if want := operationPrefix[m[1]] + shortKey(m[2]); c.Operation != want {
		return fmt.Errorf("its operation %q does not match its completing command", c.Operation)
	}
	for _, p := range append(append([]string(nil), c.Replaced...), c.Remaining...) {
		clean := filepath.Clean(p)
		if !markerPathRe.MatchString(p) || filepath.IsAbs(p) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
			return fmt.Errorf("it lists %q, which is not an encrypted file below the vault", p)
		}
	}
	return nil
}

func stagingDir(root string) string {
	return filepath.Join(root, stagingDirName)
}

func stagingPath(root, target string) string {
	return filepath.Join(stagingDir(root), relativePath(root, target)+".staging")
}

// The marker names a command for the user to run, so it lives in the user's
// own config directory, keyed by vault root, where no commit can plant one.
func markerPath(root string) string {
	base, err := os.UserConfigDir()
	if err != nil {
		fatal(fmt.Sprintf("Cannot locate the user config directory that holds pending recipient changes: %v", err))
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		fatal(err.Error())
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	}
	sum := sha256.Sum256([]byte(abs))
	return filepath.Join(base, "kint-vault", "pending", hex.EncodeToString(sum[:16])+".yaml")
}

func writeMarker(root string, change pendingChange) error {
	data, err := yaml.Marshal(change)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(markerPath(root)), 0o700); err != nil {
		return err
	}
	return config.AtomicWrite(markerPath(root), data)
}

func readMarker(root string) (*pendingChange, error) {
	data, err := os.ReadFile(markerPath(root))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var change pendingChange
	if err := yaml.Unmarshal(data, &change); err != nil {
		return nil, fmt.Errorf("%s records an interrupted recipient change but cannot be read: %v.\nRemove it and repeat the change: rm %s", markerPath(root), err, markerPath(root))
	}
	if err := change.validate(); err != nil {
		return nil, fmt.Errorf("%s is not a record this tool wrote: %v. Nothing from it was printed or run.\nRemove it: rm %s", markerPath(root), err, markerPath(root))
	}
	return &change, nil
}

func describeMarker(change *pendingChange) string {
	return fmt.Sprintf("%s was interrupted while it was replacing encrypted files: %s already serve the new recipient set, %s do not. Run: %s",
		change.Operation, describeRelatives(change.Replaced), describeRelatives(change.Remaining), change.Completing)
}

func describeRelatives(paths []string) string {
	if len(paths) == 0 {
		return "no file"
	}
	return strings.Join(paths, ", ")
}

func pendingRecipientChange(root string) *pendingChange {
	change, err := readMarker(root)
	if err != nil {
		fatal(err.Error())
	}
	return change
}

func reportPendingRecipientChange(root string) {
	if change := pendingRecipientChange(root); change != nil {
		output.Warn(describeMarker(change))
	}
}

func clearStaging(root string) {
	if err := os.RemoveAll(stagingDir(root)); err != nil {
		fatal(fmt.Sprintf("Cannot remove %s: %v.\nRemove it and repeat the command: rm -r %s", stagingDir(root), err, stagingDir(root)))
	}
}

func stageAndReplace(root string, encFiles []string, previous []*vault.DecryptResult, recipients []string, operation, completing, replacedLine string) {
	relatives := make([]string, len(encFiles))
	staged := make([]string, len(encFiles))
	for i, enc := range encFiles {
		relatives[i] = relativePath(root, enc)
		staged[i] = stagingPath(root, enc)
	}

	for i, enc := range encFiles {
		if err := vault.StageReKeyedFile(enc, staged[i], previous[i], recipients); err != nil {
			output.Err(fmt.Sprintf("Cannot prepare the replacement for %s: %v", relatives[i], err))
			clearStaging(root)
			fatal(fmt.Sprintf("%s changed nothing: %s still serve the previous recipient set, no file serves the new one. Run: %s",
				operation, describeRelatives(relatives), completing))
		}
	}

	if err := writeMarker(root, pendingChange{Operation: operation, Completing: completing, Remaining: relatives}); err != nil {
		clearStaging(root)
		fatal(fmt.Sprintf("Cannot record the pending change in %s: %v.\nNo file was replaced. Run: %s", markerPath(root), err, completing))
	}

	for i, enc := range encFiles {
		if err := vault.ReplaceWithStagedFile(staged[i], enc); err != nil {
			output.Err(fmt.Sprintf("Cannot replace %s: %v", relatives[i], err))
			clearStaging(root)
			if markerErr := writeMarker(root, pendingChange{Operation: operation, Completing: completing, Replaced: relatives[:i], Remaining: relatives[i:]}); markerErr != nil {
				fatal(markerErr.Error())
			}
			fatal(fmt.Sprintf("%s is incomplete: %s already serve the new recipient set, %s do not. Run: %s",
				operation, describeRelatives(relatives[:i]), describeRelatives(relatives[i:]), completing))
		}
		output.Ok(fmt.Sprintf("%s %s", replacedLine, relatives[i]))
	}

	clearStaging(root)
	if err := os.Remove(markerPath(root)); err != nil {
		fatal(fmt.Sprintf("Cannot remove %s: %v.\nRemove it now that the change is complete: rm %s", markerPath(root), err, markerPath(root)))
	}
}
