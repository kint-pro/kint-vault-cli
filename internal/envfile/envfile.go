// Package envfile parses and renders .env files and compares two sets of secrets.
package envfile

import (
	"fmt"
	"sort"
	"strings"
)

func Parse(content string) map[string]string {
	result := make(map[string]string)
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, raw, found := strings.Cut(line, "=")
		if !found {
			continue
		}
		result[strings.TrimSpace(key)] = parseValue(strings.TrimSpace(raw))
	}
	return result
}

func parseValue(raw string) string {
	if !quoted(raw) {
		return raw
	}
	inner := raw[1 : len(raw)-1]
	if raw[0] == '\'' {
		return inner
	}
	return unescape(inner)
}

func quoted(raw string) bool {
	if len(raw) < 2 {
		return false
	}
	first, last := raw[0], raw[len(raw)-1]
	return first == last && (first == '"' || first == '\'')
}

func unescape(s string) string {
	var out strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 == len(s) {
			out.WriteByte(s[i])
			continue
		}
		switch s[i+1] {
		case 'n':
			out.WriteByte('\n')
		case 'r':
			out.WriteByte('\r')
		case 't':
			out.WriteByte('\t')
		case '\\':
			out.WriteByte('\\')
		case '"':
			out.WriteByte('"')
		default:
			out.WriteByte(s[i])
			continue
		}
		i++
	}
	return out.String()
}

func Render(secrets map[string]string) (string, error) {
	lines := make([]string, 0, len(secrets))
	for _, key := range SortedKeys(secrets) {
		if err := checkName(key); err != nil {
			return "", err
		}
		lines = append(lines, key+"="+renderValue(secrets[key]))
	}
	return strings.Join(lines, "\n"), nil
}

func checkName(key string) error {
	if key == "" || key != strings.TrimSpace(key) || strings.ContainsAny(key, "=\n\r") || strings.HasPrefix(key, "#") {
		return fmt.Errorf("the secret named %q cannot be written to an environment file, because a name that is empty, carries an equals sign, a line break, surrounding whitespace or a leading number sign does not read back as itself.\nStore it under a name without those characters and drop this one: kint-vault set <name>=<value> and then kint-vault delete %q --yes", key, key)
	}
	return nil
}

var valueEscaper = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`, "\t", `\t`)

func renderValue(value string) string {
	if !needsQuoting(value) {
		return value
	}
	return `"` + valueEscaper.Replace(value) + `"`
}

func needsQuoting(value string) bool {
	if value == "" {
		return false
	}
	if strings.ContainsAny(value, "\n\r\t") {
		return true
	}
	if value != strings.TrimSpace(value) {
		return true
	}
	return quoted(value)
}

func SortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

type DiffData struct {
	Added    map[string]string       `json:"added"`
	Removed  map[string]string       `json:"removed"`
	Modified map[string]DiffModified `json:"modified"`
}

type DiffModified struct {
	Local  string `json:"local"`
	Remote string `json:"remote"`
}

func ComputeDiff(local, remote map[string]string) DiffData {
	added := make(map[string]string)
	removed := make(map[string]string)
	modified := make(map[string]DiffModified)

	for k, v := range remote {
		if _, ok := local[k]; !ok {
			added[k] = v
		}
	}
	for k, v := range local {
		if _, ok := remote[k]; !ok {
			removed[k] = v
		}
	}
	for k, lv := range local {
		if rv, ok := remote[k]; ok && lv != rv {
			modified[k] = DiffModified{Local: lv, Remote: rv}
		}
	}
	return DiffData{Added: added, Removed: removed, Modified: modified}
}

var namedExcludedDirectories = map[string]bool{
	"node_modules": true,
	"__pycache__":  true,
	"venv":         true,
}

// IsExcludedDir reports whether a directory should never be walked into when
// discovering vault files: known tooling directories, and any dot directory.
// Dot directories cover git's own .git as well as tools that keep their own
// state next to the project (editor caches, git worktrees, IaC state), none
// of which are places a vault file is ever meant to live.
func IsExcludedDir(name string) bool {
	return namedExcludedDirectories[name] || strings.HasPrefix(name, ".")
}

// IsSilentlyExcludedDir reports whether IsExcludedDir(name) is a well-known,
// unambiguous exclusion that callers can skip without telling the user.
func IsSilentlyExcludedDir(name string) bool {
	return namedExcludedDirectories[name] || name == ".git" || name == ".venv"
}
