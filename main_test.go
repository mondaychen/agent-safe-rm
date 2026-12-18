package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mondaychen/agent-safe-rm/internal/safepath"
)

// setup makes a directory tree and a policy that uses it.
func setup(t *testing.T) (string, safepath.Policy) {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"safe/data/deep", "outside/keep", "home/proj/sub", "home/Documents"} {
		if err := os.MkdirAll(filepath.Join(base, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{"safe/file.txt", "safe/data/deep/a.bin", "outside/keep/important.txt"} {
		if err := os.WriteFile(filepath.Join(base, f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return base, safepath.Policy{
		Roots: []string{base + "/safe"},
		Home:  base + "/home",
		Cwd:   base + "/home/proj/sub",
	}
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func run(pol safepath.Policy, args ...string) (int, string) {
	var out, errOut bytes.Buffer
	code := strict(args, pol, &out, &errOut)
	return code, out.String() + errOut.String()
}

func TestStrictDeletesInsideSafeRoot(t *testing.T) {
	base, pol := setup(t)
	if code, msg := run(pol, "-rf", base+"/safe/data", base+"/safe/file.txt"); code != 0 {
		t.Fatalf("exit %d: %s", code, msg)
	}
	if exists(base+"/safe/data") || exists(base+"/safe/file.txt") {
		t.Error("the paths still exist")
	}
	if !exists(base + "/safe") {
		t.Error("the safe root was deleted")
	}
}

func TestStrictRefusals(t *testing.T) {
	base, pol := setup(t)
	empty := "" // an unset variable
	tests := []struct{ name, operand string }{
		{"safe root itself", base + "/safe"},
		{"safe root with an empty variable", base + "/safe/" + empty},
		{"outside", base + "/outside/keep"},
		{"home", base + "/home"},
		{"file system root", "/"},
		{"empty operand", ""},
		{"dot-dot escape", base + "/safe/../outside/keep"},
		{"dot", base + "/safe/data/."},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			code, msg := run(pol, "-rf", tc.operand)
			if code != 1 || !strings.Contains(msg, "refused") {
				t.Errorf("exit %d, output: %s", code, msg)
			}
		})
	}
	if !exists(base+"/outside/keep/important.txt") || !exists(base+"/safe/file.txt") {
		t.Error("a refused command deleted a file")
	}
}

func TestStrictIsAllOrNothing(t *testing.T) {
	base, pol := setup(t)
	code, _ := run(pol, "-rf", base+"/safe/file.txt", base+"/outside/keep")
	if code != 1 {
		t.Fatalf("exit %d, want 1", code)
	}
	if !exists(base + "/safe/file.txt") {
		t.Error("the accepted path was deleted although one path was refused")
	}
}

func TestStrictSymlinks(t *testing.T) {
	base, pol := setup(t)
	link := base + "/safe/link"
	if err := os.Symlink(base+"/outside/keep", link); err != nil {
		t.Fatal(err)
	}

	// A path through the link is outside the safe root.
	if code, msg := run(pol, "-rf", link+"/important.txt"); code != 1 {
		t.Errorf("through the link: exit %d: %s", code, msg)
	}
	// A link with a trailing slash is still the link, not its target.
	if code, msg := run(pol, "-rf", link+"/"); code != 0 {
		t.Errorf("link with slash: exit %d: %s", code, msg)
	}
	if exists(link) {
		t.Error("the link still exists")
	}
	if !exists(base + "/outside/keep/important.txt") {
		t.Error("the target of the link was deleted")
	}

	// A recursive delete does not go through a link inside the directory.
	if err := os.Symlink(base+"/outside/keep", base+"/safe/data/deep/link"); err != nil {
		t.Fatal(err)
	}
	if code, msg := run(pol, "-rf", base+"/safe/data"); code != 0 {
		t.Errorf("recursive: exit %d: %s", code, msg)
	}
	if !exists(base + "/outside/keep/important.txt") {
		t.Error("the recursive delete went through a link")
	}
}

func TestStrictOptions(t *testing.T) {
	base, pol := setup(t)

	if code, msg := run(pol, base+"/safe/data"); code != 1 || !strings.Contains(msg, "is a directory") {
		t.Errorf("directory without -r: exit %d: %s", code, msg)
	}
	if code, _ := run(pol, base+"/safe/missing"); code != 1 {
		t.Errorf("missing path without -f: exit %d, want 1", code)
	}
	if code, msg := run(pol, "-f", base+"/safe/missing", base+"/safe/no/such/dir"); code != 0 {
		t.Errorf("missing path with -f: exit %d: %s", code, msg)
	}
	if code, msg := run(pol, "-rn", base+"/safe/data"); code != 0 || !strings.Contains(msg, "would remove") {
		t.Errorf("dry run: exit %d: %s", code, msg)
	}
	if !exists(base + "/safe/data") {
		t.Error("the dry run deleted the directory")
	}
	if code, msg := run(pol, "-v", "--", base+"/safe/file.txt"); code != 0 || !strings.Contains(msg, "removed") {
		t.Errorf("verbose: exit %d: %s", code, msg)
	}
	if code, _ := run(pol, "-x", base+"/safe/data"); code != 2 {
		t.Errorf("unknown option: exit %d, want 2", code)
	}
	if code, _ := run(pol); code != 2 {
		t.Errorf("no path: exit %d, want 2", code)
	}
	if code, msg := run(pol, "--roots"); code != 0 || strings.TrimSpace(msg) != base+"/safe" {
		t.Errorf("--roots: exit %d: %s", code, msg)
	}
}

func TestStrictRelativePath(t *testing.T) {
	base, pol := setup(t)
	pol.Cwd = base + "/safe"
	if code, msg := run(pol, "-r", "data"); code != 0 {
		t.Fatalf("exit %d: %s", code, msg)
	}
	if exists(base + "/safe/data") {
		t.Error("the directory still exists")
	}
	if code, _ := run(pol, "-r", "../outside"); code != 1 {
		t.Errorf("relative escape: exit %d, want 1", code)
	}
}

func TestRmOperands(t *testing.T) {
	got := rmOperands([]string{"-rf", "a", "--force", "b", "-", "--", "-c", "--d"})
	want := []string{"a", "b", "-", "-c", "--d"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestGuardRefusals(t *testing.T) {
	base, pol := setup(t)
	home := base + "/home"
	unset := ""

	blocked := [][]string{
		{"-rf", home},
		{"-rf", home + "/"},
		{"-rf", home + "/" + unset},
		{"-rf", "/" + unset},
		{"-rf", "/usr"},
		{"-rf", home + "/Documents"},
		{"-rf", "../.."},
		{"-rf", ".."},
		{"-rf", base + "/home/proj"},           // parent of cwd
		{"-rf", base + "/safe"},                // safe root itself
		{"-rf", "build", home},                 // one bad operand is sufficient
		{"-rf", "--", home},                    // after "--"
		{"-rf", base + "/safe/../home"},        // dot-dot
		{"-rf", base + "/home/proj/sub/../.."}, // ends in dot-dot
	}
	for _, args := range blocked {
		if refusals := guardRefusals(args, pol); len(refusals) == 0 {
			t.Errorf("guard allowed: rm %s", strings.Join(args, " "))
		}
	}

	// A link with a slash at the end is the directory behind the link.
	if err := os.Symlink(home, base+"/safe/homelink"); err != nil {
		t.Fatal(err)
	}
	if len(guardRefusals([]string{"-rf", base + "/safe/homelink/"}, pol)) == 0 {
		t.Error("guard allowed: rm -rf <link to home>/")
	}
	if len(guardRefusals([]string{"-rf", base + "/safe/homelink/Documents"}, pol)) == 0 {
		t.Error("guard allowed: rm -rf <link to home>/Documents")
	}

	allowed := [][]string{
		{"-rf", base + "/safe/homelink"}, // the link itself, not its target
		{"-rf", "build"},
		{"-rf", "node_modules", "dist"},
		{"-f", base + "/home/proj/sub/file.txt"},
		{"-rf", base + "/safe/data"},
		{"-rf", base + "/home/proj/other"},
		{"-rf", base + "/no/such/parent/x"},
	}
	for _, args := range allowed {
		if refusals := guardRefusals(args, pol); len(refusals) > 0 {
			t.Errorf("guard refused: rm %s: %v", strings.Join(args, " "), refusals)
		}
	}
}
