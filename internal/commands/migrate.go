package commands

import (
	"fmt"

	"github.com/kint-pro/kint-vault-cli/internal/output"
	"github.com/kint-pro/kint-vault-cli/internal/vault"
)

func CmdMigrate() {
	root := vaultRoot()
	encFiles, skipped, err := findAllEncFilesAnyEnv(root)
	if err != nil {
		fatal(err.Error())
	}
	if len(encFiles) == 0 {
		fatal(fmt.Sprintf("No encrypted files found under %s, so there is nothing to migrate", root))
	}
	reportSkippedDirs(skipped)

	migrated := 0
	abort := func(message string) {
		output.Info(migrationSummary(migrated, len(encFiles)))
		fatal(message)
	}

	for _, enc := range encFiles {
		label := relativePath(root, enc)
		recorded, err := vault.RecordedVersion(enc)
		if err != nil {
			abort(fmt.Sprintf("Cannot read %s: %v", label, err))
		}
		if recorded != vault.SupersededVersion {
			output.Info(fmt.Sprintf("%s already records format version %s", label, recorded))
			continue
		}
		if err := vault.MigrateEncryptedFile(enc); err != nil {
			abort(err.Error())
		}
		migrated++
		output.Ok(fmt.Sprintf("Migrated %s to format version %s", label, vault.FormatVersion))
	}

	output.Info(migrationSummary(migrated, len(encFiles)))
}

func migrationSummary(migrated, total int) string {
	return fmt.Sprintf("Migrated %d of %d encrypted file(s). Commit the result before anyone writes the vault again", migrated, total)
}
