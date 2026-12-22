package commands

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"filippo.io/age"
	"github.com/kint-pro/kint-vault-cli/internal/config"
	"github.com/kint-pro/kint-vault-cli/internal/vault"
	"gopkg.in/yaml.v3"
)

func TestInitDoesNotJoinExistingConfig(t *testing.T) {
	tmpDir := t.TempDir()
	origDir, _ := os.Getwd()
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origDir)

	identityA, _ := age.GenerateX25519Identity()
	pubkeyA := identityA.Recipient().String()

	cfg := config.Config{Env: "dev", Recipients: []string{pubkeyA}}
	data, _ := yaml.Marshal(&cfg)
	os.WriteFile(config.ConfigFile, data, 0o644)
	before, _ := os.ReadFile(config.ConfigFile)

	identityB, _ := age.GenerateX25519Identity()
	pubkeyB := identityB.Recipient().String()
	keyFileB := filepath.Join(tmpDir, "age_key_b.txt")
	keyContent := fmt.Sprintf("# created: by kint-vault\n# public key: %s\n%s\n",
		pubkeyB, identityB.String())
	os.WriteFile(keyFileB, []byte(keyContent), 0o600)

	t.Setenv("SOPS_AGE_KEY_FILE", keyFileB)

	if err := doInit("", false); err != nil {
		t.Fatalf("init in an existing vault must report the public key and stop: %v", err)
	}

	after, _ := os.ReadFile(config.ConfigFile)
	if string(after) != string(before) {
		t.Fatalf("init must not modify the shared configuration, got %q", string(after))
	}

	var result config.Config
	yaml.Unmarshal(after, &result)
	for _, r := range result.Recipients {
		if r == pubkeyB {
			t.Fatal("init added the caller to the configured recipients")
		}
	}
}

func TestInitAlreadyInitialized(t *testing.T) {
	tmpDir := t.TempDir()
	origDir, _ := os.Getwd()
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origDir)

	identity, _ := age.GenerateX25519Identity()
	pubkey := identity.Recipient().String()

	cfg := config.Config{Env: "dev", Recipients: []string{pubkey}}
	data, _ := yaml.Marshal(&cfg)
	os.WriteFile(config.ConfigFile, data, 0o644)

	keyFile := filepath.Join(tmpDir, "age_key.txt")
	keyContent := fmt.Sprintf("# created: by kint-vault\n# public key: %s\n%s\n",
		pubkey, identity.String())
	os.WriteFile(keyFile, []byte(keyContent), 0o600)

	t.Setenv("SOPS_AGE_KEY_FILE", keyFile)

	err := doInit("", false)
	if err != nil {
		t.Fatalf("init should succeed when already initialized: %v", err)
	}

	cfgData, _ := os.ReadFile(config.ConfigFile)
	var result config.Config
	yaml.Unmarshal(cfgData, &result)

	if len(result.Recipients) != 1 {
		t.Fatalf("expected 1 recipient (no duplicate), got %d: %v", len(result.Recipients), result.Recipients)
	}
}

func TestInitCreatesTheEncryptedFileForTheChosenEnvironment(t *testing.T) {
	tmpDir := t.TempDir()
	origDir, _ := os.Getwd()
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origDir)

	identity, _ := age.GenerateX25519Identity()
	pubkey := identity.Recipient().String()
	keyFile := filepath.Join(tmpDir, "age_key.txt")
	keyContent := fmt.Sprintf("# created: by kint-vault\n# public key: %s\n%s\n", pubkey, identity.String())
	os.WriteFile(keyFile, []byte(keyContent), 0o600)
	t.Setenv("SOPS_AGE_KEY_FILE", keyFile)

	if err := doInit("staging", false); err != nil {
		t.Fatalf("init must succeed in an empty directory: %v", err)
	}

	enc := ".env.staging.enc"
	if _, err := os.Stat(enc); err != nil {
		t.Fatalf("initialization must create the encrypted file for the chosen environment: %v", err)
	}

	secrets, err := vault.ReadEncryptedFile(enc, []string{pubkey})
	if err != nil {
		t.Fatalf("the file initialization wrote must read back: %v", err)
	}
	if len(secrets) != 0 {
		t.Fatalf("initialization must not put secrets in the file, got %v", secrets)
	}

	recorded, err := vault.RecordedVersion(enc)
	if err != nil {
		t.Fatal(err)
	}
	if recorded != vault.FormatVersion {
		t.Fatalf("the file must record the implemented format version, got %q", recorded)
	}
}

func TestInitRefusesAnInvalidEnvironmentName(t *testing.T) {
	tmpDir := t.TempDir()
	origDir, _ := os.Getwd()
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origDir)

	identity, _ := age.GenerateX25519Identity()
	pubkey := identity.Recipient().String()
	keyFile := filepath.Join(tmpDir, "age_key.txt")
	keyContent := fmt.Sprintf("# created: by kint-vault\n# public key: %s\n%s\n", pubkey, identity.String())
	os.WriteFile(keyFile, []byte(keyContent), 0o600)
	t.Setenv("SOPS_AGE_KEY_FILE", keyFile)

	if err := doInit("../escape", false); err == nil {
		t.Fatal("an environment name outside the accepted alphabet must be refused")
	}
	if _, err := os.Stat(config.ConfigFile); err == nil {
		t.Fatal("a refused environment name must leave no configuration behind")
	}
}

func TestInitCreatesAMissingEncryptedFileForAnInitializedVault(t *testing.T) {
	tmpDir := t.TempDir()
	origDir, _ := os.Getwd()
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origDir)

	identity, _ := age.GenerateX25519Identity()
	pubkey := identity.Recipient().String()
	keyFile := filepath.Join(tmpDir, "age_key.txt")
	keyContent := fmt.Sprintf("# created: by kint-vault\n# public key: %s\n%s\n", pubkey, identity.String())
	os.WriteFile(keyFile, []byte(keyContent), 0o600)
	t.Setenv("SOPS_AGE_KEY_FILE", keyFile)

	if err := doInit("dev", false); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(".env.dev.enc"); err != nil {
		t.Fatal(err)
	}

	if err := doInit("dev", false); err != nil {
		t.Fatalf("initializing an existing vault must succeed: %v", err)
	}
	if _, err := os.Stat(".env.dev.enc"); err != nil {
		t.Fatalf("reporting the vault as initialized must be true, so the missing file is created: %v", err)
	}
}

func TestInitRefusesEncryptedFilesWithoutAConfiguration(t *testing.T) {
	tmpDir := t.TempDir()
	origDir, _ := os.Getwd()
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origDir)

	identity, _ := age.GenerateX25519Identity()
	pubkey := identity.Recipient().String()
	keyFile := filepath.Join(tmpDir, "age_key.txt")
	keyContent := fmt.Sprintf("# created: by kint-vault\n# public key: %s\n%s\n", pubkey, identity.String())
	os.WriteFile(keyFile, []byte(keyContent), 0o600)
	t.Setenv("SOPS_AGE_KEY_FILE", keyFile)

	foreign, _ := age.GenerateX25519Identity()
	if err := vault.WriteEncryptedFile(".env.dev.enc", map[string]string{"A": "1"}, []string{foreign.Recipient().String()}); err != nil {
		t.Fatal(err)
	}

	err := doInit("dev", false)
	if err == nil {
		t.Fatal("a directory holding encrypted files without a configuration must not be adopted")
	}
	if !strings.Contains(err.Error(), ".env.dev.enc") {
		t.Fatalf("the refusal must name the file it found, got %q", err)
	}
	if _, statErr := os.Stat(config.ConfigFile); statErr == nil {
		t.Fatal("a refused initialization must leave no configuration behind")
	}
}

func TestInitInANestedGroupLeavesTheParentConfigUntouched(t *testing.T) {
	tmpDir := t.TempDir()
	origDir, _ := os.Getwd()
	defer os.Chdir(origDir)

	identityA, _ := age.GenerateX25519Identity()
	parent := config.Config{Env: "dev", Recipients: []string{identityA.Recipient().String()}}
	data, _ := yaml.Marshal(&parent)
	os.WriteFile(filepath.Join(tmpDir, config.ConfigFile), data, 0o644)
	before, _ := os.ReadFile(filepath.Join(tmpDir, config.ConfigFile))

	group := filepath.Join(tmpDir, "vault", "developer")
	os.MkdirAll(group, 0o755)
	if err := os.Chdir(group); err != nil {
		t.Fatal(err)
	}

	identityB, _ := age.GenerateX25519Identity()
	pubkeyB := identityB.Recipient().String()
	keyFileB := filepath.Join(tmpDir, "age_key_b.txt")
	os.WriteFile(keyFileB, []byte(fmt.Sprintf("# public key: %s\n%s\n", pubkeyB, identityB.String())), 0o600)
	t.Setenv("SOPS_AGE_KEY_FILE", keyFileB)

	if err := doInit("dev", false); err != nil {
		t.Fatalf("init in a subfolder of a vault must create the group's own vault: %v", err)
	}

	after, _ := os.ReadFile(filepath.Join(tmpDir, config.ConfigFile))
	if string(after) != string(before) {
		t.Fatalf("init in a nested group must not modify the parent configuration, got %q", string(after))
	}
	groupData, err := os.ReadFile(filepath.Join(group, config.ConfigFile))
	if err != nil {
		t.Fatalf("init must write the group's own configuration: %v", err)
	}
	var groupCfg config.Config
	yaml.Unmarshal(groupData, &groupCfg)
	if len(groupCfg.Recipients) != 1 || groupCfg.Recipients[0] != pubkeyB {
		t.Fatalf("the group must start with only the caller as recipient, got %v", groupCfg.Recipients)
	}
}
