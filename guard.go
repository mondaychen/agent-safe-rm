package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"

	"github.com/mondaychen/agent-safe-rm/internal/safepath"
)

const guardName = "rm (agent-safe-rm guard)"

// realRmCandidates are the locations of the real rm. The guard does not
// search PATH, because PATH is where the guard itself is installed.
var realRmCandidates = []string{"/bin/rm", "/usr/bin/rm"}

// rmOperands returns the arguments of rm that are paths. rm has no
// option that takes a separate value, thus each argument that starts
// with "-" before "--" is an option.
func rmOperands(args []string) []string {
	var operands []string
	for i, a := range args {
		if a == "--" {
			return append(operands, args[i+1:]...)
		}
		if strings.HasPrefix(a, "-") && len(a) > 1 {
			continue
		}
		operands = append(operands, a)
	}
	return operands
}

// guardRefusals returns one message for each operand that the guard
// refuses. An operand that does not exist goes through, because the real
// rm gives the correct error for it.
func guardRefusals(args []string, pol safepath.Policy) []string {
	var refusals []string
	for _, op := range rmOperands(args) {
		target, err := safepath.ResolveFollow(op, pol.Cwd)
		if errors.Is(err, safepath.ErrDot) {
			refusals = append(refusals, fmt.Sprintf("%q: %v", op, err))
			continue
		}
		if err != nil {
			continue
		}
		if reason := pol.Catastrophic(target); reason != "" {
			refusals = append(refusals, fmt.Sprintf("%q resolves to %s, which is %s", op, target, reason))
		}
	}
	return refusals
}

func runGuard(args []string) int {
	pol, err := loadPolicy()
	if err != nil {
		// A bad configuration must not stop the guard. Continue with no
		// safe roots: the guard then refuses more, not less.
		fmt.Fprintf(os.Stderr, "%s: warning: %v\n", guardName, err)
		pol.Roots = nil
	}
	if refusals := guardRefusals(args, pol); len(refusals) > 0 {
		for _, r := range refusals {
			fmt.Fprintf(os.Stderr, "%s: refused: %s\n", guardName, r)
		}
		fmt.Fprintf(os.Stderr, "%s: nothing was deleted. If the user wants this deletion, ask the user to run the command.\n", guardName)
		fmt.Fprintf(os.Stderr, "%s: for temporary files, use: %s\n", guardName, prog)
		return 1
	}

	var self os.FileInfo
	if exe, err := os.Executable(); err == nil {
		self, _ = os.Stat(exe)
	}
	for _, real := range realRmCandidates {
		fi, err := os.Stat(real)
		if err != nil || (self != nil && os.SameFile(fi, self)) {
			continue
		}
		err = syscall.Exec(real, append([]string{"rm"}, args...), os.Environ())
		fmt.Fprintf(os.Stderr, "%s: cannot run %s: %v\n", guardName, real, err)
		return 126
	}
	fmt.Fprintf(os.Stderr, "%s: cannot find the real rm\n", guardName)
	return 127
}
