package commands

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/kint-pro/kint-vault-cli/internal/vault"
)

type nestedVault struct {
	path       string
	recipients []string
	files      []string
}

func collectNestedVaults(root string) []nestedVault {
	var out []nestedVault
	var visit func(dir string)
	visit = func(dir string) {
		_, skipped, err := findAllEncFilesAnyEnv(dir)
		if err != nil {
			fatal(err.Error())
		}
		for _, s := range skipped {
			if !s.nested {
				continue
			}
			abs := filepath.Join(dir, s.path)
			files, _, err := findAllEncFilesAnyEnv(abs)
			if err != nil {
				fatal(err.Error())
			}
			out = append(out, nestedVault{path: relativePath(root, abs), recipients: s.recipients, files: files})
			visit(abs)
		}
	}
	visit(root)
	return out
}

func sameKeys(a, b []string) bool {
	x, y := slices.Clone(a), slices.Clone(b)
	slices.Sort(x)
	slices.Sort(y)
	return slices.Equal(slices.Compact(x), slices.Compact(y))
}

// guardNestedVaults stops a vault-wide recipient operation that would report
// success while a separate vault below root, at any depth, still serves the
// revoked key, or while a separate vault's config and files disagree on who
// may read them: a config planted over existing files looks exactly like that,
// whether it drops their recipients or adds a key of its own.
func guardNestedVaults(root string, revoked string) {
	var adopted, still []string
	for _, n := range collectNestedVaults(root) {
		granted := revoked != "" && slices.Contains(n.recipients, revoked)
		for _, enc := range n.files {
			recorded, err := vault.RecordedRecipients(enc)
			if err != nil {
				fatal(fmt.Sprintf("Cannot read %s, so nothing was changed: %v", relativePath(root, enc), err))
			}
			granted = granted || (revoked != "" && slices.Contains(recorded, revoked))
			if !sameKeys(recorded, n.recipients) {
				adopted = append(adopted, relativePath(root, enc))
			}
		}
		if granted {
			still = append(still, n.path)
		}
	}
	if len(adopted) > 0 {
		fatal(fmt.Sprintf("%s record different recipients than the config of their separate vault lists. A config placed over existing files looks like this and would hide them from rotation and revocation, so nothing was changed.\nCheck who added that config (git log -- <dir>/.kint-vault.yaml) and remove it, or finish the separate vault's recipient change inside it (kint-vault doctor names the step)",
			strings.Join(adopted, ", ")))
	}
	if len(still) > 0 {
		steps := make([]string, len(still))
		for i, dir := range still {
			steps[i] = fmt.Sprintf("(cd %s && kint-vault remove-recipient %s)", shellQuote(dir), revoked)
		}
		fatal(fmt.Sprintf("%s still has access through the separate vault(s) %s, which this revocation does not reach. Nothing was changed.\nRevoke there first, then repeat here: %s",
			shortKey(revoked), strings.Join(still, ", "), strings.Join(steps, " && ")))
	}
}

// Directory names come from the repository, so a printed command must not let
// one of them run anything.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
