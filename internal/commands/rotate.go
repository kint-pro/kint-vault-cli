package commands

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/kint-pro/kint-vault-cli/internal/backend"
	"github.com/kint-pro/kint-vault-cli/internal/config"
	"github.com/kint-pro/kint-vault-cli/internal/output"
)

func CmdRotate(envOverride string, all bool) {
	cfg := loadConfig(envOverride)

	if all {
		guardNestedVaults(vaultRoot(), cfg.Recipients, "")
		root, encFiles := encFilesForEnv(cfg)
		for _, enc := range encFiles {
			if err := backend.ReEncrypt(cfg, enc); err != nil {
				fatal(err.Error())
			}
			rel, _ := filepath.Rel(root, enc)
			output.Ok(fmt.Sprintf("Rotated data key for %s", rel))
		}
		return
	}

	enc := config.EncFile(cfg)
	if _, err := os.Stat(enc); os.IsNotExist(err) {
		fatal(fmt.Sprintf("No encrypted secrets: %s", enc))
	}
	if err := backend.ReEncrypt(cfg, enc); err != nil {
		fatal(err.Error())
	}
	output.Ok(fmt.Sprintf("Rotated data key for %s", enc))
}
