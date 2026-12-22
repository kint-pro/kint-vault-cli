package commands

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"filippo.io/age"
	"github.com/kint-pro/kint-vault-cli/internal/config"
	"github.com/kint-pro/kint-vault-cli/internal/output"
	"github.com/kint-pro/kint-vault-cli/internal/vault"
	"gopkg.in/yaml.v3"
)

func CmdInit(env string, force bool) {
	if err := doInit(env, force); err != nil {
		fatal(err.Error())
	}
}

func doInit(env string, force bool) error {
	configPath := config.ConfigFile
	configExists := false
	if _, err := os.Stat(configPath); err == nil {
		configExists = true
	}

	if !configExists {
		if err := refuseAdoptingForeignFiles(); err != nil {
			return err
		}
	}

	keyFile := config.AgeKeyFile()
	var pubkey string
	if _, err := os.Stat(keyFile); err == nil {
		var err error
		pubkey, err = config.ReadAgePubkey(keyFile)
		if err != nil {
			return err
		}
		output.Info("Using existing age key")
	} else {
		identity, err := age.GenerateX25519Identity()
		if err != nil {
			return fmt.Errorf("failed to generate age key: %v", err)
		}
		pubkey = identity.Recipient().String()

		dir := filepath.Dir(keyFile)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("failed to create key directory: %v", err)
		}

		keyContent := fmt.Sprintf("# created: by kint-vault\n# public key: %s\n%s\n",
			pubkey, identity.String())
		if err := os.WriteFile(keyFile, []byte(keyContent), 0o600); err != nil {
			return fmt.Errorf("failed to write key file: %v", err)
		}
		config.RestrictFile(keyFile)
		output.Ok("Generated age key")
	}

	if configExists && !force {
		existing, err := config.LoadConfig("")
		if err != nil {
			return err
		}
		for _, r := range existing.Recipients {
			if r == pubkey {
				if err := guardEnvCollision(".", envName(existing)); err != nil {
					return err
				}
				if err := createEncryptedFileIfAbsent(config.EncFile(existing), existing.Recipients); err != nil {
					return err
				}
				output.Info("Already initialized")
				output.Info(fmt.Sprintf("Your public key: %s", pubkey))
				return nil
			}
		}
		output.Info(fmt.Sprintf("A vault already exists here (env: %s), and initialization does not join it", existing.Env))
		output.Info(fmt.Sprintf("Your public key: %s", pubkey))
		output.Info(fmt.Sprintf("A current recipient grants you access with: kint-vault add-recipient %s", pubkey))
		return nil
	}

	if env == "" {
		env = prompt("Default environment", "dev")
	}
	if err := guardEnvCollision(".", env); err != nil {
		return err
	}

	recipients := []string{pubkey}
	if configExists {
		existing, err := config.LoadConfig("")
		if err == nil && len(existing.Recipients) > 0 {
			recipients = existing.Recipients
			found := false
			for _, r := range recipients {
				if r == pubkey {
					found = true
					break
				}
			}
			if !found {
				recipients = append(recipients, pubkey)
			}
		}
	}

	cfg := &config.Config{Env: env, Recipients: recipients}
	data, _ := yaml.Marshal(cfg)
	if err := os.WriteFile(configPath, data, 0o644); err != nil {
		return err
	}

	gitignore := ".gitignore"
	entries := []string{".env", markerFileName, stagingDirName + "/"}
	if _, err := os.Stat(gitignore); err == nil {
		content, _ := os.ReadFile(gitignore)
		existing := make(map[string]bool)
		for _, line := range strings.Split(string(content), "\n") {
			existing[strings.TrimSpace(line)] = true
		}
		var toAdd []string
		for _, e := range entries {
			if !existing[e] {
				toAdd = append(toAdd, e)
			}
		}
		if len(toAdd) > 0 {
			f, err := os.OpenFile(gitignore, os.O_APPEND|os.O_WRONLY, 0o644)
			if err == nil {
				f.WriteString("\n" + strings.Join(toAdd, "\n") + "\n")
				f.Close()
			}
			output.Info(fmt.Sprintf("Added to .gitignore: %s", strings.Join(toAdd, ", ")))
		}
	} else {
		os.WriteFile(gitignore, []byte(strings.Join(entries, "\n")+"\n"), 0o644)
		output.Info("Created .gitignore")
	}

	if err := createEncryptedFileIfAbsent(config.EncFile(cfg), recipients); err != nil {
		return err
	}

	output.Ok(fmt.Sprintf("Initialized (env: %s)", env))
	output.Info(fmt.Sprintf("Your public key: %s", pubkey))
	output.Info("Share this key with your team to be added as recipient")
	return nil
}

func createEncryptedFileIfAbsent(enc string, recipients []string) error {
	if _, err := os.Stat(enc); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := vault.WriteEncryptedFile(enc, map[string]string{}, recipients); err != nil {
		return err
	}
	output.Ok(fmt.Sprintf("Created %s, which holds no secrets yet", enc))
	return nil
}

func refuseAdoptingForeignFiles() error {
	encFiles, _, err := findAllEncFilesAnyEnv(".")
	if err != nil {
		return err
	}
	if len(encFiles) == 0 {
		return nil
	}
	wd, err := os.Getwd()
	if err != nil {
		return err
	}
	return fmt.Errorf("%s already holds encrypted files (%s) but no %s, and initializing here would record your key as the only recipient while those files stay wrapped for a set this command cannot determine.\nRestore the configuration that belongs to them: git checkout -- %s, or ask a current recipient for a copy",
		wd, strings.Join(encFiles, ", "), config.ConfigFile, config.ConfigFile)
}
