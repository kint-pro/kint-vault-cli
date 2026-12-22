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

// guardNestedVaults stops a vault-wide recipient operation that would report
// success while a separate vault below root, at any depth, still serves the
// revoked key, or while files of this vault sit under a config that does not
// list their recipients, which is what a planted config looks like.
func guardNestedVaults(root string, parentRecipients []string, revoked string) {
	var adopted, still []string
	for _, n := range collectNestedVaults(root) {
		granted := revoked != "" && slices.Contains(n.recipients, revoked)
		for _, enc := range n.files {
			recorded, err := vault.RecordedRecipients(enc)
			if err != nil {
				fatal(fmt.Sprintf("Cannot read %s, so nothing was changed: %v", relativePath(root, enc), err))
			}
			granted = granted || (revoked != "" && slices.Contains(recorded, revoked))
			for _, r := range recorded {
				if r != revoked && slices.Contains(parentRecipients, r) && !slices.Contains(n.recipients, r) {
					adopted = append(adopted, relativePath(root, enc))
					break
				}
			}
		}
		if granted {
			still = append(still, n.path)
		}
	}
	if len(adopted) > 0 {
		fatal(fmt.Sprintf("%s record recipients of this vault that the config of their separate vault does not list. A config placed over files of this vault hides them from rotation and revocation, so nothing was changed.\nCheck who added that config (git log -- <dir>/.kint-vault.yaml) and remove it, or finish the separate vault's recipient change inside it (kint-vault doctor names the step)",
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
