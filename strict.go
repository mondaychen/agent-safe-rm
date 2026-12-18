package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"

	"github.com/mondaychen/agent-safe-rm/internal/safepath"
)

const strictUsage = `Usage: agent-safe-rm [-rfvdn] [--] PATH...
       agent-safe-rm --roots | --version

Deletes PATH only if it is inside a safe root. If one PATH is outside the
safe roots, the command deletes nothing.

  -r, -R, --recursive  remove directories and their contents
  -f, --force          ignore paths that do not exist
  -v, --verbose        print each path that is removed
  -d, --dir            remove empty directories
  -n, --dry-run        print what the command would remove, remove nothing
      --roots          print the safe roots
      --version        print the version
      --help           print this help

The safe roots come from ~/.config/agent-safe-rm/roots (one path on each
line). Without this file, the safe root is /tmp.
`

type strictOpts struct {
	recursive, force, verbose, dir, dryRun bool
	showRoots, showVersion, help           bool
}

func parseStrict(args []string) (strictOpts, []string, error) {
	var o strictOpts
	var operands []string
	for i, a := range args {
		switch {
		case a == "--":
			return o, append(operands, args[i+1:]...), nil
		case strings.HasPrefix(a, "--"):
			switch a {
			case "--recursive":
				o.recursive = true
			case "--force":
				o.force = true
			case "--verbose":
				o.verbose = true
			case "--dir":
				o.dir = true
			case "--dry-run":
				o.dryRun = true
			case "--roots":
				o.showRoots = true
			case "--version":
				o.showVersion = true
			case "--help":
				o.help = true
			default:
				return o, nil, fmt.Errorf("unknown option %s", a)
			}
		case strings.HasPrefix(a, "-") && len(a) > 1:
			for _, c := range a[1:] {
				switch c {
				case 'r', 'R':
					o.recursive = true
				case 'f':
					o.force = true
				case 'v':
					o.verbose = true
				case 'd':
					o.dir = true
				case 'n':
					o.dryRun = true
				default:
					return o, nil, fmt.Errorf("unknown option -%c", c)
				}
			}
		default:
			operands = append(operands, a)
		}
	}
	return o, operands, nil
}

func runStrict(args []string) int {
	pol, err := loadPolicy()
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", prog, err)
		return 2
	}
	return strict(args, pol, os.Stdout, os.Stderr)
}

// strict is the strict mode. It returns the exit code:
// 0 for success, 1 for a refusal or a delete error, 2 for a usage error.
func strict(args []string, pol safepath.Policy, stdout, stderr io.Writer) int {
	o, operands, err := parseStrict(args)
	if err != nil {
		fmt.Fprintf(stderr, "%s: %v\n%s", prog, err, strictUsage)
		return 2
	}
	if o.help {
		fmt.Fprint(stdout, strictUsage)
		return 0
	}
	if o.showVersion {
		fmt.Fprintf(stdout, "%s %s\n", prog, version)
		return 0
	}
	if o.showRoots {
		for _, r := range pol.Roots {
			fmt.Fprintln(stdout, r)
		}
		return 0
	}
	if len(operands) == 0 {
		if o.force {
			return 0
		}
		fmt.Fprintf(stderr, "%s: no path given\n%s", prog, strictUsage)
		return 2
	}

	// Step 1: examine all operands. Delete nothing until all are accepted.
	type job struct{ operand, target, root string }
	var jobs []job
	var refusals []string
	failed := false
	for _, op := range operands {
		target, err := safepath.Resolve(op, pol.Cwd)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			if !o.force {
				fmt.Fprintf(stderr, "%s: %s: no such file or directory\n", prog, op)
				failed = true
			}
			continue
		case errors.Is(err, safepath.ErrEmpty), errors.Is(err, safepath.ErrDot):
			refusals = append(refusals, fmt.Sprintf("%q: %v", op, err))
			continue
		case err != nil:
			refusals = append(refusals, fmt.Sprintf("%q: cannot resolve the path: %v", op, err))
			continue
		}
		root, ok := pol.SafeRoot(target)
		if !ok {
			why := "is not inside a safe root"
			for _, r := range pol.Roots {
				if r == target {
					why = "is a safe root itself (delete its contents, not the root)"
				}
			}
			refusals = append(refusals, fmt.Sprintf("%q resolves to %s, which %s", op, target, why))
			continue
		}
		jobs = append(jobs, job{op, target, root})
	}
	if len(refusals) > 0 {
		for _, r := range refusals {
			fmt.Fprintf(stderr, "%s: refused: %s\n", prog, r)
		}
		fmt.Fprintf(stderr, "%s: nothing was deleted. Safe roots: %s\n", prog, strings.Join(pol.Roots, ", "))
		fmt.Fprintf(stderr, "%s: to delete a path outside the safe roots, use rm and get the approval of the user.\n", prog)
		return 1
	}

	// Step 2: delete. Each delete goes through os.Root, thus the operating
	// system refuses an operation that escapes the safe root, also when a
	// path changes between step 1 and step 2.
	open := map[string]*os.Root{}
	defer func() {
		for _, r := range open {
			r.Close()
		}
	}()
	for _, j := range jobs {
		root := open[j.root]
		if root == nil {
			root, err = os.OpenRoot(j.root)
			if err != nil {
				fmt.Fprintf(stderr, "%s: %v\n", prog, err)
				failed = true
				continue
			}
			open[j.root] = root
		}
		rel := j.target[len(j.root)+1:]

		fi, err := root.Lstat(rel)
		if errors.Is(err, fs.ErrNotExist) {
			if !o.force {
				fmt.Fprintf(stderr, "%s: %s: no such file or directory\n", prog, j.operand)
				failed = true
			}
			continue
		}
		if err != nil {
			fmt.Fprintf(stderr, "%s: %s: %v\n", prog, j.operand, err)
			failed = true
			continue
		}
		if fi.IsDir() && !o.recursive && !o.dir {
			fmt.Fprintf(stderr, "%s: %s: is a directory (use -r)\n", prog, j.operand)
			failed = true
			continue
		}
		if o.dryRun {
			fmt.Fprintf(stdout, "would remove %s\n", j.target)
			continue
		}
		if fi.IsDir() && o.recursive {
			err = root.RemoveAll(rel)
		} else {
			err = root.Remove(rel)
		}
		if err != nil {
			fmt.Fprintf(stderr, "%s: %s: %v\n", prog, j.operand, err)
			failed = true
			continue
		}
		if o.verbose {
			fmt.Fprintf(stdout, "removed %s\n", j.target)
		}
	}
	if failed {
		return 1
	}
	return 0
}
