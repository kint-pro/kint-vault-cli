package commands

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/kint-pro/kint-vault-cli/internal/config"
	"github.com/kint-pro/kint-vault-cli/internal/output"
	"github.com/kint-pro/kint-vault-cli/internal/vault"
)

func shortKey(pubkey string) string {
	if len(pubkey) > 20 {
		return pubkey[:20] + "..."
	}
	return pubkey
}

func relativePath(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		fatal(err.Error())
	}
	return rel
}

func CmdAddRecipient(pubkey string) {
	if !strings.HasPrefix(pubkey, "age1") {
		fatal("Invalid age public key (must start with age1)")
	}

	cfg := loadConfig("")

	for _, r := range cfg.Recipients {
		if r == pubkey {
			fatal("Recipient already exists")
		}
	}

	root := vaultRoot()
	encFiles, skipped, err := findAllEncFilesAnyEnv(root)
	if err != nil {
		fatal(err.Error())
	}
	if len(encFiles) == 0 {
		fatal(fmt.Sprintf("No encrypted files found under %s, so %s was granted nothing", root, shortKey(pubkey)))
	}
	reportSkippedDirs(skipped)
	guardNestedVaults(root, cfg.Recipients, "")

	previous := make([]*vault.DecryptResult, len(encFiles))
	for i, enc := range encFiles {
		result, err := vault.DecryptForRekey(enc)
		if err != nil {
			fatal(fmt.Sprintf("Cannot read %s, so the grant was not started: %v", relativePath(root, enc), err))
		}
		previous[i] = result
	}

	widened := append(append([]string(nil), cfg.Recipients...), pubkey)

	stageAndReplace(root, encFiles, previous, widened,
		fmt.Sprintf("The grant of %s", shortKey(pubkey)),
		"kint-vault add-recipient "+pubkey,
		"Updated keys in")

	cfg.Recipients = widened
	if err := config.SaveConfig(cfg); err != nil {
		fatal(err.Error())
	}
	output.Ok(fmt.Sprintf("Added recipient: %s", shortKey(pubkey)))
}

func recordedAnywhere(files []*vault.DecryptResult, pubkey string) bool {
	for _, file := range files {
		for _, r := range file.Recipients {
			if r == pubkey {
				return true
			}
		}
	}
	return false
}

func CmdRemoveRecipient(pubkey string) {
	cfg := loadConfig("")

	idx := -1
	for i, r := range cfg.Recipients {
		if r == pubkey {
			idx = i
			break
		}
	}
	if idx >= 0 && len(cfg.Recipients) == 1 {
		fatal("Cannot remove last recipient")
	}

	root := vaultRoot()
	encFiles, skipped, err := findAllEncFilesAnyEnv(root)
	if err != nil {
		fatal(err.Error())
	}
	if len(encFiles) == 0 {
		fatal(fmt.Sprintf("No encrypted files found under %s, so %s was not revoked from anything", root, shortKey(pubkey)))
	}
	reportSkippedDirs(skipped)
	guardNestedVaults(root, cfg.Recipients, pubkey)

	previous := make([]*vault.DecryptResult, len(encFiles))
	for i, enc := range encFiles {
		result, err := vault.DecryptForRekey(enc)
		if err != nil {
			fatal(fmt.Sprintf("Cannot read %s, so the revocation was not started: %v", relativePath(root, enc), err))
		}
		previous[i] = result
	}

	narrowed := cfg.Recipients
	if idx >= 0 {
		narrowed = append(cfg.Recipients[:idx:idx], cfg.Recipients[idx+1:]...)
	} else if !recordedAnywhere(previous, pubkey) {
		fatal("Recipient not found")
	} else {
		output.Info(fmt.Sprintf("%s is not configured but is still recorded in encrypted files, so this run completes an interrupted revocation", shortKey(pubkey)))
	}

	stageAndReplace(root, encFiles, previous, narrowed,
		fmt.Sprintf("The revocation of %s", shortKey(pubkey)),
		"kint-vault remove-recipient "+pubkey,
		"Updated keys and rotated data key in")

	cfg.Recipients = narrowed
	if err := config.SaveConfig(cfg); err != nil {
		fatal(err.Error())
	}
	output.Ok(fmt.Sprintf("Removed recipient: %s", shortKey(pubkey)))
	output.Info("Removed recipients can still decrypt old versions from git history. Change the secret itself when that matters")
}
