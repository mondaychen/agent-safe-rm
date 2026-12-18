package safepath

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// tree makes base/safe, base/outside and base/home and returns base as a
// real path.
func tree(t *testing.T) string {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"safe", "outside/sub", "home/proj/sub", "home/Documents"} {
		if err := os.MkdirAll(filepath.Join(base, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return base
}

func TestResolve(t *testing.T) {
	base := tree(t)
	// safe/link -> outside/sub
	if err := os.Symlink(filepath.Join(base, "outside/sub"), filepath.Join(base, "safe/link")); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name, operand, want string
		wantErr             error
	}{
		{"absolute", base + "/safe/x", base + "/safe/x", nil},
		{"relative", "safe/x", base + "/safe/x", nil},
		{"trailing slash", base + "/safe/x///", base + "/safe/x", nil},
		{"last symlink is not followed", base + "/safe/link", base + "/safe/link", nil},
		{"symlink in the parent is followed", base + "/safe/link/victim", base + "/outside/sub/victim", nil},
		{"dot-dot after a symlink is physical", base + "/safe/link/../victim", base + "/outside/victim", nil},
		{"plain dot-dot", base + "/safe/../outside", base + "/outside", nil},
		{"root", "/", "/", nil},
		{"empty", "", "", ErrEmpty},
		{"dot", base + "/safe/.", "", ErrDot},
		{"dot-dot last", base + "/safe/..", "", ErrDot},
		{"dot-dot with slash", "../", "", ErrDot},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Resolve(tc.operand, base)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("error = %v, want %v", err, tc.wantErr)
			}
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}

	if _, err := Resolve(base+"/missing/x", base); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing parent: error = %v, want not-exist", err)
	}
}

func TestInside(t *testing.T) {
	tests := []struct {
		parent, child string
		want          bool
	}{
		{"/tmp", "/tmp/a", true},
		{"/tmp", "/tmp", false},
		{"/tmp", "/tmpfoo", false},
		{"/tmp/a", "/tmp", false},
		{"/", "/tmp", true},
		{"/", "/", false},
	}
	for _, tc := range tests {
		if got := Inside(tc.parent, tc.child); got != tc.want {
			t.Errorf("Inside(%q, %q) = %v, want %v", tc.parent, tc.child, got, tc.want)
		}
	}
}

func TestSafeRoot(t *testing.T) {
	p := Policy{Roots: []string{"/tmp", "/tmp/nested"}}
	if r, ok := p.SafeRoot("/tmp/a/b"); !ok || r != "/tmp" {
		t.Errorf("got %q %v", r, ok)
	}
	if r, ok := p.SafeRoot("/tmp/nested/x"); !ok || r != "/tmp/nested" {
		t.Errorf("nested: got %q %v, want the longest root", r, ok)
	}
	for _, target := range []string{"/tmp", "/tmp/nested", "/", "/home/u", "/tmpx/a"} {
		if _, ok := p.SafeRoot(target); ok {
			t.Errorf("SafeRoot(%q) = true, want false", target)
		}
	}
}

func TestCatastrophic(t *testing.T) {
	base := tree(t)
	p := Policy{
		Roots: []string{base + "/safe"},
		Home:  base + "/home",
		Cwd:   base + "/home/proj/sub",
	}
	if err := os.WriteFile(base+"/home/notes.txt", nil, 0o644); err != nil {
		t.Fatal(err)
	}

	blocked := []string{
		"/",
		"/usr",
		base + "/safe",           // a safe root itself
		base,                     // parent of the safe root and of home
		base + "/home",           // home
		base + "/home/Documents", // top-level directory of home
		base + "/home/proj",      // parent of cwd
		base + "/home/proj/sub",  // cwd
	}
	for _, target := range blocked {
		if p.Catastrophic(target) == "" {
			t.Errorf("Catastrophic(%q) = allowed, want blocked", target)
		}
	}

	allowed := []string{
		base + "/safe/data",           // inside a safe root
		base + "/home/notes.txt",      // a file in home
		base + "/home/proj/sub/build", // inside the project
		base + "/home/proj/other",
		base + "/outside/sub",
	}
	for _, target := range allowed {
		if reason := p.Catastrophic(target); reason != "" {
			t.Errorf("Catastrophic(%q) = %q, want allowed", target, reason)
		}
	}
}

func TestLoadRoots(t *testing.T) {
	base := tree(t)
	home := base + "/home"
	cfg := base + "/roots"

	// No file: the default roots. On Linux the test directory is in /tmp,
	// thus this check uses a home directory that is not in /tmp.
	roots, err := LoadRoots(cfg, "/home/nobody")
	if err != nil {
		t.Fatal(err)
	}
	wantTmp, _ := filepath.EvalSymlinks("/tmp")
	if len(roots) != 1 || roots[0] != wantTmp {
		t.Errorf("default roots = %v, want [%s]", roots, wantTmp)
	}

	// Comments, empty lines, "~", and a root that does not exist.
	content := "# comment\n\n" + base + "/safe\n~/proj\n" + base + "/missing\n"
	if err := os.WriteFile(cfg, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	roots, err = LoadRoots(cfg, home)
	if err != nil {
		t.Fatal(err)
	}
	if len(roots) != 2 || roots[0] != base+"/safe" || roots[1] != home+"/proj" {
		t.Errorf("roots = %v", roots)
	}

	// Unsafe or incorrect roots are errors.
	for _, bad := range []string{"/", home, base, "~", "relative/path"} {
		if err := os.WriteFile(cfg, []byte(bad+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadRoots(cfg, home); err == nil {
			t.Errorf("root %q: no error, want an error", bad)
		}
	}
}
