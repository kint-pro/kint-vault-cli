package commands

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/kint-pro/kint-vault-cli/internal/backend"
	"github.com/kint-pro/kint-vault-cli/internal/config"
	"github.com/kint-pro/kint-vault-cli/internal/envfile"
	"github.com/kint-pro/kint-vault-cli/internal/output"
)

func renderSecrets(secrets map[string]string) string {
	rendered, err := envfile.Render(secrets)
	if err != nil {
		fatal(err.Error())
	}
	return rendered
}

func pullSingle(cfg *config.Config, encPath, outputPath string, force bool) {
	dir := filepath.Dir(encPath)
	remote, err := backend.Decrypt(cfg, dir)
	if err != nil {
		fatal(err.Error())
	}
	data := renderSecrets(remote) + "\n"

	resolved, err := filepath.Abs(outputPath)
	if err != nil {
		fatal(err.Error())
	}
	parentDir := filepath.Dir(resolved)
	if _, err := os.Stat(parentDir); os.IsNotExist(err) {
		fatal(fmt.Sprintf("Directory does not exist: %s", parentDir))
	}

	if _, err := os.Stat(resolved); err == nil {
		existing, err := os.ReadFile(resolved)
		if err != nil {
			fatal(err.Error())
		}
		local := envfile.Parse(string(existing))
		diff := formatDiff(local, remote)
		if diff == "No differences" {
			output.Info("No differences, skipping")
			return
		}
		if !force {
			output.Warn(fmt.Sprintf("%s already exists. Differences:", outputPath))
			fmt.Println(diff)
			if !confirm("Overwrite local .env? [y/N]") {
				fatal("Aborted")
			}
		} else {
			output.Warn("Overwriting. Differences:")
			fmt.Println(diff)
		}
		output.Warn("Previous local .env:")
		fmt.Println(renderSecrets(local))
		writeEnvFile(resolved, data, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
	} else {
		writeEnvFile(resolved, data, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	}

	output.Ok(fmt.Sprintf("Decrypted %d secrets → %s", len(remote), outputPath))
}

func writeEnvFile(path, data string, flags int) {
	fd, err := os.OpenFile(path, flags, 0o600)
	if err != nil {
		fatal(err.Error())
	}
	if _, err := fd.WriteString(data); err != nil {
		fd.Close()
		fatal(err.Error())
	}
	if err := fd.Close(); err != nil {
		fatal(err.Error())
	}
}

func CmdPull(envOverride string, outputFile string, asJSON, stdout, force, all bool) {
	cfg := loadConfig(envOverride)

	if all {
		root, encFiles := encFilesForEnv(cfg)
		output.Info(fmt.Sprintf("Found %d encrypted file(s):", len(encFiles)))
		for _, f := range encFiles {
			fmt.Printf("  %s\n", relativePath(root, f))
		}
		for _, enc := range encFiles {
			pullSingle(cfg, enc, filepath.Join(filepath.Dir(enc), ".env"), force)
		}
		return
	}

	if asJSON {
		secrets, err := backend.Decrypt(cfg, "")
		if err != nil {
			fatal(err.Error())
		}
		data, err := json.MarshalIndent(secrets, "", "  ")
		if err != nil {
			fatal(err.Error())
		}
		fmt.Println(string(data))
		return
	}

	if stdout {
		secrets, err := backend.Decrypt(cfg, "")
		if err != nil {
			fatal(err.Error())
		}
		fmt.Println(renderSecrets(secrets))
		return
	}

	out := outputFile
	if out == "" {
		out = ".env"
	}
	pullSingle(cfg, config.EncFile(cfg), out, force)
}
