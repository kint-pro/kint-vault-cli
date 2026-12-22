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
)

func recipientAgreementCheck(enc string, recorded, configured []string) output.Check {
	missing := difference(configured, recorded)
	extra := difference(recorded, configured)
	if len(missing) == 0 && len(extra) == 0 {
		return output.Check{Name: fmt.Sprintf("Recorded recipients match configuration (%s)", enc), Passed: true}
	}
	var parts []string
	if len(extra) > 0 {
		parts = append(parts, fmt.Sprintf("the file records %s, which the configuration does not list", strings.Join(extra, ", ")))
	}
	if len(missing) > 0 {
		parts = append(parts, fmt.Sprintf("the configuration lists %s, which the file does not record", strings.Join(missing, ", ")))
	}
	return output.Check{
		Name:   fmt.Sprintf("Recorded recipients match configuration (%s)", enc),
		Passed: false,
		Detail: strings.Join(parts, "; ") + ". " + vault.RepairAdvice(recorded, configured),
	}
}

func formatVersionCheck(enc, version string) output.Check {
	name := fmt.Sprintf("Format version (%s)", enc)
	switch version {
	case vault.FormatVersion:
		return output.Check{Name: name, Passed: true, Detail: version}
	case vault.SupersededVersion:
		return output.Check{
			Name:   name,
			Passed: false,
			Detail: fmt.Sprintf("the file records version %s, which a superseded integrity rule wrote. Run once: kint-vault migrate", version),
		}
	default:
		return output.Check{
			Name:   name,
			Passed: false,
			Detail: fmt.Sprintf("the file records version %q, and this build implements version %s", version, vault.FormatVersion),
		}
	}
}

func integrityCheck(enc string, failure error) output.Check {
	name := fmt.Sprintf("Integrity verified (%s)", enc)
	if failure == nil {
		return output.Check{Name: name, Passed: true}
	}
	return output.Check{Name: name, Passed: false, Detail: failure.Error()}
}

func difference(from, without []string) []string {
	var out []string
	for _, candidate := range from {
		found := false
		for _, other := range without {
			if candidate == other {
				found = true
				break
			}
		}
		if !found {
			out = append(out, candidate)
		}
	}
	return out
}

func pendingChangeCheck(root string) output.Check {
	name := "No interrupted recipient change"
	change := pendingRecipientChange(root)
	if change == nil {
		return output.Check{Name: name, Passed: true}
	}
	return output.Check{Name: name, Passed: false, Detail: describeMarker(change)}
}

func caseCollisionChecks(root string, encFiles []string) []output.Check {
	groups := make(map[string][]string)
	var order []string
	for _, path := range encFiles {
		key := filepath.Dir(path) + "\x00" + strings.ToLower(envOfEncFile(filepath.Base(path)))
		if _, seen := groups[key]; !seen {
			order = append(order, key)
		}
		groups[key] = append(groups[key], path)
	}

	var checks []output.Check
	for _, key := range order {
		paths := groups[key]
		if len(paths) < 2 {
			continue
		}
		names := make([]string, 0, len(paths))
		labels := make([]string, 0, len(paths))
		var steps []string
		if directory := relativePath(root, filepath.Dir(paths[0])); directory != "." {
			steps = append(steps, "cd "+directory)
		}
		for i, path := range paths {
			name := envOfEncFile(filepath.Base(path))
			names = append(names, name)
			labels = append(labels, relativePath(root, path))
			redirect := ">>"
			if i == 0 {
				redirect = ">"
			}
			steps = append(steps, fmt.Sprintf("kint-vault pull --env %s --stdout %s .env", name, redirect))
		}
		for _, path := range paths[1:] {
			steps = append(steps, "rm "+filepath.Base(path))
		}
		steps = append(steps, fmt.Sprintf("kint-vault push --env %s --yes", names[0]))
		checks = append(checks, output.Check{
			Name:   fmt.Sprintf("Environment names free of case collisions (%s)", strings.Join(labels, ", ")),
			Passed: false,
			Detail: fmt.Sprintf("environments %s designate one file on a case-folding filesystem, so this repository holds different data on different machines. Consolidate them into %s: %s",
				strings.Join(names, " and "), names[0], strings.Join(steps, " && ")),
		})
	}
	return checks
}

func CmdDoctor(envOverride string) {
	cfg, err := config.LoadConfig(envOverride)
	if err != nil {
		fatal(err.Error())
	}
	if err := config.ValidateEnvName(envName(cfg)); err != nil {
		fatal(err.Error())
	}

	var checks []output.Check

	checks = append(checks, output.Check{
		Name:   fmt.Sprintf("Config file (%s)", config.ConfigFile),
		Passed: true,
		Detail: "age",
	})

	ageKeyEnv := os.Getenv("SOPS_AGE_KEY")
	keyFile := config.AgeKeyFile()
	var pubkey string

	if ageKeyEnv != "" {
		identities, err := age.ParseIdentities(strings.NewReader(ageKeyEnv))
		if err == nil {
			for _, id := range identities {
				if x, ok := id.(*age.X25519Identity); ok {
					pubkey = x.Recipient().String()
					break
				}
			}
		}
		if pubkey == "" {
			prefix := "# public key: "
			for _, line := range strings.Split(ageKeyEnv, "\n") {
				if strings.HasPrefix(line, prefix) {
					pubkey = strings.TrimSpace(line[len(prefix):])
					break
				}
			}
		}
		detail := "set"
		if pubkey != "" && len(pubkey) > 20 {
			detail = pubkey[:20] + "..."
		} else if pubkey != "" {
			detail = pubkey
		}
		checks = append(checks, output.Check{Name: "age key (SOPS_AGE_KEY)", Passed: true, Detail: detail})
	} else if _, err := os.Stat(keyFile); err == nil {
		pubkey, err = config.ReadAgePubkey(keyFile)
		if err != nil {
			fatal(err.Error())
		}
		detail := pubkey
		if len(detail) > 20 {
			detail = detail[:20] + "..."
		}
		checks = append(checks, output.Check{Name: "age key exists", Passed: true, Detail: detail})
	} else {
		checks = append(checks, output.Check{Name: "age key exists", Passed: false, Detail: "Run: kint-vault init"})
		output.PrintChecks(checks)
		os.Exit(1)
	}

	recipients := cfg.Recipients
	checks = append(checks, output.Check{
		Name:   "Recipients configured",
		Passed: len(recipients) > 0,
		Detail: fmt.Sprintf("%d recipient(s)", len(recipients)),
	})
	if len(recipients) == 0 {
		output.PrintChecks(checks)
		os.Exit(1)
	}

	if pubkey == "" {
		checks = append(checks, output.Check{
			Name:   "Your key in recipients",
			Passed: true,
			Detail: "skipped (no public key to check)",
		})
	} else {
		found := false
		for _, r := range recipients {
			if r == pubkey {
				found = true
				break
			}
		}
		if found {
			checks = append(checks, output.Check{Name: "Your key in recipients", Passed: true})
		} else {
			checks = append(checks, output.Check{
				Name:   "Your key in recipients",
				Passed: false,
				Detail: "Ask team to run: kint-vault add-recipient <your-key>",
			})
		}
	}

	enc := config.EncFile(cfg)
	if _, err := os.Stat(enc); err == nil {
		checks = append(checks, output.Check{
			Name:   fmt.Sprintf("Encrypted file (%s)", enc),
			Passed: true,
		})
	} else {
		checks = append(checks, output.Check{
			Name:   fmt.Sprintf("Encrypted file (%s)", enc),
			Passed: false,
			Detail: "Run: kint-vault push",
		})
	}

	root := vaultRoot()
	checks = append(checks, pendingChangeCheck(root))
	encFiles, skipped, err := findAllEncFilesAnyEnv(root)
	if err != nil {
		checks = append(checks, output.Check{
			Name:   fmt.Sprintf("Encrypted files discoverable (%s)", root),
			Passed: false,
			Detail: err.Error(),
		})
		output.PrintChecks(checks)
		os.Exit(1)
	}
	reportSkippedDirs(skipped)
	checks = append(checks, caseCollisionChecks(root, encFiles)...)
	for _, path := range encFiles {
		label := relativePath(root, path)
		audit, err := vault.InspectFile(path)
		if err != nil {
			checks = append(checks, output.Check{
				Name:   fmt.Sprintf("Decryption works (%s)", label),
				Passed: false,
				Detail: err.Error(),
			})
			continue
		}
		checks = append(checks, output.Check{
			Name:   fmt.Sprintf("Decryption works (%s)", label),
			Passed: true,
			Detail: fmt.Sprintf("%d secrets", audit.SecretCount),
		})
		checks = append(checks, formatVersionCheck(label, audit.Version))
		if audit.Version == vault.FormatVersion {
			checks = append(checks, integrityCheck(label, audit.Integrity))
		}
		checks = append(checks, recipientAgreementCheck(label, audit.Recipients, recipients))
	}

	output.PrintChecks(checks)

	allPassed := true
	for _, c := range checks {
		if !c.Passed {
			allPassed = false
			break
		}
	}
	if !allPassed {
		os.Exit(1)
	}
}
