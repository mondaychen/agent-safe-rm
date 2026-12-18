// Package safepath holds the path rules that the two commands share:
// how to find the real path that an rm operand names, and how to decide
// if that path is inside a safe root or is a catastrophic target.
package safepath

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var (
	// ErrEmpty is the result for an empty operand, for example an unset variable.
	ErrEmpty = errors.New("the path is empty")
	// ErrDot is the result for an operand that ends in "." or "..".
	ErrDot = errors.New(`"." and ".." cannot be removed`)
)

// DefaultRoots are the safe roots when there is no configuration file.
var DefaultRoots = []string{"/tmp"}

// Resolve returns the real absolute path that an rm operand names.
//
// It resolves symbolic links and ".." in the parent directory in the same
// way as the kernel. It does not follow the last component, because rm
// removes a symbolic link and not the target of the link.
//
// The operand is not cleaned as text first. A text clean of
// "/tmp/link/../x" gives "/tmp/x", but if "link" is a symbolic link the
// kernel goes to a different directory.
func Resolve(operand, cwd string) (string, error) {
	if operand == "" {
		return "", ErrEmpty
	}
	p := operand
	if !strings.HasPrefix(p, "/") {
		p = cwd + "/" + p
	}
	p = strings.TrimRight(p, "/")
	if p == "" {
		return "/", nil
	}
	i := strings.LastIndex(p, "/")
	dir, base := p[:i], p[i+1:]
	if dir == "" {
		dir = "/"
	}
	if base == "." || base == ".." {
		return "", ErrDot
	}
	realDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", err
	}
	return filepath.Join(realDir, base), nil
}

// ResolveFollow is Resolve for an operand that goes to the real rm.
//
// The real rm follows a symbolic link when the operand has a slash at the
// end ("link/"): it then works on the directory that the link points to.
// For such an operand, ResolveFollow returns that directory.
func ResolveFollow(operand, cwd string) (string, error) {
	target, err := Resolve(operand, cwd)
	if err != nil {
		return "", err
	}
	if strings.HasSuffix(operand, "/") {
		if real, err := filepath.EvalSymlinks(target); err == nil {
			return real, nil
		}
	}
	return target, nil
}

// Inside reports if child is below parent. A path is not inside itself.
func Inside(parent, child string) bool {
	if parent == "/" {
		return child != "/" && strings.HasPrefix(child, "/")
	}
	return strings.HasPrefix(child, parent+"/")
}

// Policy is the data that the path rules use. All paths must be real
// paths (absolute, with symbolic links resolved).
type Policy struct {
	Roots []string // safe roots
	Home  string   // home directory of the user
	Cwd   string   // current working directory
}

// SafeRoot returns the safe root that contains target. It returns false
// if target is not inside a safe root, or if target is a safe root itself.
func (p Policy) SafeRoot(target string) (string, bool) {
	best := ""
	for _, r := range p.Roots {
		if target == r {
			return "", false
		}
		if Inside(r, target) && len(r) > len(best) {
			best = r
		}
	}
	return best, best != ""
}

// Catastrophic returns the reason why the rm guard must refuse target.
// It returns an empty string if the guard lets target through.
func (p Policy) Catastrophic(target string) string {
	if _, ok := p.SafeRoot(target); ok {
		return ""
	}
	if target == "/" {
		return "the root of the file system"
	}
	if filepath.Dir(target) == "/" {
		return "a top-level directory of the file system"
	}
	for _, r := range p.Roots {
		if target == r {
			return "a safe root itself (delete its contents, not the root)"
		}
		if Inside(target, r) {
			return "a parent of a safe root"
		}
	}
	if p.Home != "" {
		if target == p.Home {
			return "the home directory"
		}
		if Inside(target, p.Home) {
			return "a parent of the home directory"
		}
		if filepath.Dir(target) == p.Home {
			if fi, err := os.Lstat(target); err == nil && fi.IsDir() {
				return "a top-level directory of the home directory"
			}
		}
	}
	if p.Cwd != "" {
		if target == p.Cwd {
			return "the current working directory"
		}
		if Inside(target, p.Cwd) {
			return "a parent of the current working directory"
		}
	}
	return ""
}

// LoadRoots reads the safe roots from the configuration file at path.
// The file has one absolute path on each line. A line that starts with
// "#" is a comment. "~" at the start of a path is the home directory.
//
// If the file does not exist, the result is DefaultRoots. A root that
// does not exist on disk is ignored. A root that contains the home
// directory is an error, because such a root makes the tool unsafe.
func LoadRoots(path, home string) ([]string, error) {
	lines := DefaultRoots
	f, err := os.Open(path)
	switch {
	case err == nil:
		defer f.Close()
		lines = nil
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			lines = append(lines, line)
		}
		if err := sc.Err(); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
	case !errors.Is(err, os.ErrNotExist):
		return nil, err
	}

	var roots []string
	for _, line := range lines {
		raw := line
		if line == "~" || strings.HasPrefix(line, "~/") {
			line = home + line[1:]
		}
		if !filepath.IsAbs(line) {
			return nil, fmt.Errorf("%s: safe root %q is not an absolute path", path, raw)
		}
		real, err := filepath.EvalSymlinks(line)
		if err != nil {
			continue // the root does not exist: ignore it
		}
		if real == "/" || real == home || Inside(real, home) {
			return nil, fmt.Errorf("%s: safe root %q contains the home directory", path, raw)
		}
		roots = append(roots, real)
	}
	return roots, nil
}
