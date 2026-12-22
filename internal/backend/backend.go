package backend

import (
	"fmt"
	"os"

	"github.com/kint-pro/kint-vault-cli/internal/config"
	"github.com/kint-pro/kint-vault-cli/internal/envfile"
	"github.com/kint-pro/kint-vault-cli/internal/vault"
)

func guardWrite(cfg *config.Config, enc string) error {
	if err := vault.GuardVersion(enc); err != nil {
		return err
	}
	return vault.GuardWidening(enc, cfg.Recipients)
}

func Decrypt(cfg *config.Config, directory string) (map[string]string, error) {
	enc := config.ResolveEnc(cfg, directory)
	if _, err := os.Stat(enc); os.IsNotExist(err) {
		return nil, fmt.Errorf("No encrypted secrets: %s. Run: kint-vault push", enc)
	}

	return vault.ReadEncryptedFile(enc, cfg.Recipients)
}

func DecryptForUpdate(cfg *config.Config) (*vault.DecryptResult, error) {
	enc := config.EncFile(cfg)
	if err := guardWrite(cfg, enc); err != nil {
		return nil, err
	}
	if _, err := os.Stat(enc); os.IsNotExist(err) {
		return nil, fmt.Errorf("No encrypted secrets: %s. Run: kint-vault push", enc)
	}
	return vault.DecryptForUpdate(enc, cfg.Recipients)
}

func EncryptFile(cfg *config.Config, inputFile, directory string) error {
	data, err := os.ReadFile(inputFile)
	if err != nil {
		return err
	}
	secrets := envfile.Parse(string(data))
	enc := config.ResolveEnc(cfg, directory)

	if err := guardWrite(cfg, enc); err != nil {
		return err
	}

	if _, err := os.Stat(enc); err != nil {
		if !os.IsNotExist(err) {
			return err
		}
		return vault.WriteEncryptedFile(enc, secrets, cfg.Recipients)
	}

	existing, err := vault.DecryptForUpdate(enc, cfg.Recipients)
	if err != nil {
		return err
	}
	return vault.UpdateEncryptedFile(enc, secrets, cfg.Recipients, existing)
}

func Update(cfg *config.Config, secrets map[string]string, previous *vault.DecryptResult) error {
	enc := config.EncFile(cfg)
	if err := guardWrite(cfg, enc); err != nil {
		return err
	}
	return vault.UpdateEncryptedFile(enc, secrets, cfg.Recipients, previous)
}

func ReEncrypt(cfg *config.Config, encPath string) error {
	previous, err := vault.DecryptForRekey(encPath)
	if err != nil {
		return err
	}
	if err := vault.GuardNarrowing(encPath, previous.Recipients, cfg.Recipients); err != nil {
		return err
	}
	return vault.ReKeyEncryptedFile(encPath, previous, cfg.Recipients)
}
