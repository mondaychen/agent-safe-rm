// Command agent-safe-rm is a delete tool for coding agents.
//
// It has two modes, selected by the name that starts it:
//
//   - agent-safe-rm: deletes only inside the safe roots (strict mode).
//   - rm (a symbolic link to this binary): refuses catastrophic targets,
//     then runs the real rm (guard mode).
package main

import (
	"fmt"
	"os"
	"os/user"
	"path/filepath"

	"github.com/mondaychen/agent-safe-rm/internal/safepath"
)

const prog = "agent-safe-rm"

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	if filepath.Base(os.Args[0]) == "rm" {
		os.Exit(runGuard(os.Args[1:]))
	}
	os.Exit(runStrict(os.Args[1:]))
}

// configPath returns the location of the safe-roots file.
func configPath(home string) string {
	return filepath.Join(home, ".config", prog, "roots")
}

// loadPolicy collects the home directory, the working directory and the
// safe roots. It does not use environment variables for the roots,
// because a wrong variable is the accident that this tool prevents.
func loadPolicy() (safepath.Policy, error) {
	var p safepath.Policy

	home := ""
	if u, err := user.Current(); err == nil {
		home = u.HomeDir
	}
	if home == "" {
		h, err := os.UserHomeDir()
		if err != nil {
			return p, fmt.Errorf("cannot find the home directory: %w", err)
		}
		home = h
	}
	configHome := home
	if real, err := filepath.EvalSymlinks(home); err == nil {
		home = real
	}
	p.Home = home

	cwd, err := os.Getwd()
	if err != nil {
		return p, fmt.Errorf("cannot find the working directory: %w", err)
	}
	if real, err := filepath.EvalSymlinks(cwd); err == nil {
		cwd = real
	}
	p.Cwd = cwd

	roots, err := safepath.LoadRoots(configPath(configHome), home)
	if err != nil {
		return p, err
	}
	p.Roots = roots
	return p, nil
}
