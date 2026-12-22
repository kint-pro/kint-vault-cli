package commands

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/kint-pro/kint-vault-cli/internal/backend"
	"github.com/kint-pro/kint-vault-cli/internal/config"
	"github.com/kint-pro/kint-vault-cli/internal/envfile"
	"github.com/kint-pro/kint-vault-cli/internal/output"
)

func CmdSet(envOverride string, pairs []string) {
	cfg := loadConfig(envOverride)

	result, err := backend.DecryptForUpdate(cfg)
	if err != nil {
		fatal(err.Error())
	}

	secrets := result.Secrets

	for _, pair := range pairs {
		key, value, found := strings.Cut(pair, "=")
		if !found {
			fatal(fmt.Sprintf("Invalid format: %s. Use KEY=VALUE", pair))
		}
		if strings.HasPrefix(key, "kv_") {
			fatal(fmt.Sprintf("Key %q uses reserved prefix \"kv_\"", key))
		}
		secrets[key] = value
		output.Ok(fmt.Sprintf("Set %s", key))
	}

	if err := backend.Update(cfg, secrets, result); err != nil {
		fatal(err.Error())
	}
}

func CmdGet(envOverride, key string) {
	cfg := loadConfig(envOverride)

	secrets, err := backend.Decrypt(cfg, "")
	if err != nil {
		fatal(err.Error())
	}

	val, ok := secrets[key]
	if !ok {
		fatal(fmt.Sprintf("Key not found: %s", key))
	}
	fmt.Println(val)
}

func CmdDelete(envOverride string, keys []string, yes bool) {
	cfg := loadConfig(envOverride)

	result, err := backend.DecryptForUpdate(cfg)
	if err != nil {
		fatal(err.Error())
	}

	secrets := result.Secrets

	if !yes {
		output.Info(fmt.Sprintf("Will delete from %s:", config.EncFile(cfg)))
		for _, key := range keys {
			fmt.Printf("  %s\n", key)
		}
		if !confirm("Continue? [y/N]") {
			fatal("Aborted")
		}
	}

	for _, key := range keys {
		if _, ok := secrets[key]; !ok {
			fatal(fmt.Sprintf("Key not found: %s", key))
		}
		delete(secrets, key)
		output.Ok(fmt.Sprintf("Deleted %s", key))
	}

	if err := backend.Update(cfg, secrets, result); err != nil {
		fatal(err.Error())
	}
}

func CmdList(envOverride string, asJSON, all bool) {
	cfg := loadConfig(envOverride)

	if all {
		root, encFiles := encFilesForEnv(cfg)

		type listData struct {
			label string
			keys  []string
		}
		results := runParallel(len(encFiles), func(i int) (string, interface{}, error) {
			dir := filepath.Dir(encFiles[i])
			label, err := filepath.Rel(root, dir)
			if err != nil {
				return "", nil, err
			}
			secrets, err := backend.Decrypt(cfg, dir)
			if err != nil {
				return "", nil, err
			}
			return "", &listData{label: label, keys: envfile.SortedKeys(secrets)}, nil
		})
		if err := collectErrors(results); err != nil {
			fatal(err.Error())
		}

		if asJSON {
			result := make(map[string][]string)
			for _, r := range results {
				d := r.Data.(*listData)
				result[d.label] = d.keys
			}
			data, err := json.MarshalIndent(result, "", "  ")
			if err != nil {
				fatal(err.Error())
			}
			fmt.Println(string(data))
		} else {
			for _, r := range results {
				d := r.Data.(*listData)
				output.Info(fmt.Sprintf("%s (%d keys):", d.label, len(d.keys)))
				for _, k := range d.keys {
					fmt.Printf("  %s\n", k)
				}
			}
		}
		return
	}

	secrets, err := backend.Decrypt(cfg, "")
	if err != nil {
		fatal(err.Error())
	}

	keys := envfile.SortedKeys(secrets)
	if asJSON {
		data, err := json.MarshalIndent(keys, "", "  ")
		if err != nil {
			fatal(err.Error())
		}
		fmt.Println(string(data))
	} else {
		for _, k := range keys {
			fmt.Println(k)
		}
	}
}
