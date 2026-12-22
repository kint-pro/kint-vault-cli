package commands

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/kint-pro/kint-vault-cli/internal/backend"
	"github.com/kint-pro/kint-vault-cli/internal/config"
	"github.com/kint-pro/kint-vault-cli/internal/envfile"
	"github.com/kint-pro/kint-vault-cli/internal/output"
)

func CmdEdit(envOverride string) {
	cfg := loadConfig(envOverride)

	enc := config.EncFile(cfg)
	result, err := backend.DecryptForUpdate(cfg)
	if err != nil {
		fatal(err.Error())
	}

	rendered, err := envfile.Render(result.Secrets)
	if err != nil {
		fatal(err.Error())
	}

	tmpFile, err := os.CreateTemp("", "kint-vault-edit-*.env")
	if err != nil {
		fatal(err.Error())
	}
	tmpPath := tmpFile.Name()
	defer os.Remove(tmpPath)

	if _, err := tmpFile.WriteString(rendered + "\n"); err != nil {
		fatal(err.Error())
	}
	if err := tmpFile.Close(); err != nil {
		fatal(err.Error())
	}
	config.RestrictFile(tmpPath)

	runEditor(enc, tmpPath)

	edited, err := os.ReadFile(tmpPath)
	if err != nil {
		fatal(err.Error())
	}

	if err := backend.Update(cfg, envfile.Parse(string(edited)), result); err != nil {
		fatal(err.Error())
	}

	output.Ok(fmt.Sprintf("Saved %s", enc))
}

func runEditor(enc, tmpPath string) {
	editor := os.Getenv("EDITOR")
	if editor == "" {
		editor = "vi"
	}
	words := strings.Fields(editor)
	if len(words) == 0 {
		fatal(fmt.Sprintf("EDITOR is set to %q, which names no program, so %s was not changed.\nSet it to the editor you want and repeat: EDITOR=vi kint-vault edit", editor, enc))
	}

	cmd := exec.Command(words[0], append(words[1:], tmpPath)...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	err := cmd.Run()
	if err == nil {
		return
	}

	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		fatal(fmt.Sprintf("Cannot start the editor %q: %v, so %s was not changed. EDITOR is split on whitespace into a program and its arguments, so a program path containing a space needs a wrapper script.\nPoint EDITOR at a program that exists and repeat, for example: EDITOR=vi kint-vault edit", editor, err, enc))
	}
	if exitErr.ExitCode() < 0 {
		exitWith(1, fmt.Sprintf("The editor %q was ended by a signal (%s), so %s was not changed.\nLet it exit normally and repeat: kint-vault edit", editor, exitErr.ProcessState, enc))
	}
	exitWith(exitErr.ExitCode(), fmt.Sprintf("The editor %q reported a failure (exit %d), so %s was not changed.\nResolve what the editor reported and repeat: kint-vault edit", editor, exitErr.ExitCode(), enc))
}
