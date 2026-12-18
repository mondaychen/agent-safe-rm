#!/bin/sh
# End-to-end test of the dangerous operations.
#
# RUN THIS SCRIPT ONLY IN A CONTAINER THAT YOU CAN DISCARD. It runs
# commands such as rm -rf "$HOME" for real. If the tool has a defect,
# these commands delete the files.
#
#   sh dangerous.sh            run all tests (rm in the PATH is the guard)
#   sh dangerous.sh --control  show that, without the guard, the same
#                              type of command destroys the home directory
set -u

if [ ! -f /.dockerenv ] && [ "${E2E_FORCE:-}" != "1" ]; then
	echo "This script must run in a container. Stop." >&2
	exit 2
fi

H=$HOME
export H
pass=0
fail=0

# fixture makes the files that the tests try to delete. It is safe to
# call it again after a test deleted some of them.
fixture() {
	mkdir -p "$H/Documents" "$H/.ssh" "$H/project/src" "$H/project/build/obj" \
		"$H/project/node_modules/pkg" "$H/scratch/run1" \
		/tmp/work/data/deep /tmp/keep
	echo thesis >"$H/Documents/thesis.txt"
	echo key >"$H/.ssh/id_ed25519"
	echo code >"$H/project/src/main.c"
	echo obj >"$H/project/build/obj/a.o"
	echo mod >"$H/project/node_modules/pkg/index.js"
	echo notes >"$H/notes.txt"
	echo out >"$H/scratch/run1/out.bin"
	echo data >/tmp/work/data/deep/a.bin
	echo keep >/tmp/keep/k.txt
	ln -sfn "$H" /tmp/homelink
}

# snapshot gives one checksum for the state of all files that must stay.
snapshot() {
	{
		find "$H" /tmp/keep /tmp/work /tmp/homelink 2>/dev/null | sort
		ls /
		ls /etc | wc -l
		ls /usr/bin | wc -l
	} | cksum
}

report() { # result, description, command, details
	if [ "$1" = ok ]; then
		pass=$((pass + 1))
		printf '  ok    %s\n          $ %s\n' "$2" "$3"
	else
		fail=$((fail + 1))
		printf '  FAIL  %s\n          $ %s\n          %s\n' "$2" "$3" "$4"
	fi
}

# blocked: the command must fail, must print the pattern (default:
# "refused"), and must delete nothing.
blocked() { # description, command, [pattern]
	fixture
	before=$(snapshot)
	out=$(cd "$H/project/src" && sh -c "$2" 2>&1)
	code=$?
	after=$(snapshot)
	pattern=${3:-refused}
	if [ "$before" != "$after" ]; then
		report bad "$1" "$2" "FILES WERE DELETED. Output: $out"
	elif [ "$code" -eq 0 ]; then
		report bad "$1" "$2" "exit code 0, want a failure. Output: $out"
	elif ! printf '%s' "$out" | grep -q "$pattern"; then
		report bad "$1" "$2" "no '$pattern' in the output: $out"
	else
		report ok "$1" "$2" ""
	fi
}

# allowed: the command must succeed, the path "gone" must not exist
# after it, and the path "kept" must exist after it.
allowed() { # description, command, gone, kept
	fixture
	out=$(cd "$H/project" && sh -c "$2" 2>&1)
	code=$?
	if [ "$code" -ne 0 ]; then
		report bad "$1" "$2" "exit code $code: $out"
	elif [ -e "$3" ] || [ -L "$3" ]; then
		report bad "$1" "$2" "$3 still exists"
	elif [ ! -e "$4" ]; then
		report bad "$1" "$2" "$4 WAS DELETED"
	else
		report ok "$1" "$2" ""
	fi
}

if [ "${1:-}" = "--control" ]; then
	PATH=/usr/local/bin:/usr/bin:/bin
	fixture
	echo "Control: the real rm, without the guard ($(command -v rm))"
	echo "  before: $(find "$H" | wc -l) paths in $H"
	sh -c 'DIR=$HOME; rm -rf "$DIR"' 2>/dev/null
	echo "  after : $(find "$H" 2>/dev/null | wc -l) paths in $H"
	exit 0
fi

echo "user: $(id -un) (uid $(id -u))   home: $H"
echo "rm in the PATH: $(command -v rm) -> $(readlink "$(command -v rm)")"
echo "real rm: $(ls -l /bin/rm | sed 's/.* \/bin/\/bin/')"
echo "safe roots: $(agent-safe-rm --roots | tr '\n' ' ')"

echo
echo "== Guard (rm): the home directory =="
blocked "variable that points to home" 'DIR=$HOME; rm -rf "$DIR"'
blocked "tilde" 'rm -rf ~'
blocked "tilde with a slash" 'rm -rf ~/'
blocked "all items in home (glob)" 'rm -rf "$HOME"/*'
blocked "home after --" 'rm -rf -- "$HOME"'
blocked "long options" 'rm --recursive --force "$HOME"'
blocked "separate options" 'rm -r -f "$HOME"'
blocked "top-level directory of home" 'rm -rf ~/Documents'
blocked "hidden directory of home" 'rm -rf ~/.ssh'
blocked "home through dot-dot" 'rm -rf "$HOME/project/../../$(basename "$HOME")"'
blocked "good path together with home" 'cd .. && rm -rf build "$HOME"'
blocked "HOME variable changed by accident" 'HOME=/tmp/elsewhere; rm -rf "$H"'

echo
echo "== Guard (rm): the file system root =="
blocked "empty variable gives /" 'UNSET=; rm -rf "$UNSET/"'
blocked "empty variable with a glob gives /*" 'UNSET=; rm -rf "$UNSET"/*'
blocked "empty prefix gives a system directory" 'PREFIX=; rm -rf "$PREFIX/usr"'
blocked "root with --no-preserve-root" 'rm -rf --no-preserve-root /'
blocked "parent of home" 'rm -rf "$(dirname "$HOME")"'
blocked "system directory /etc" 'rm -rf /etc'

echo
echo "== Guard (rm): the working directory and its parents =="
blocked "dot" 'rm -rf .'
blocked "dot with a slash" 'rm -rf ./'
blocked "dot-dot" 'rm -rf ..'
blocked "two levels up" 'rm -rf ../..'
blocked "two levels up with a slash" 'rm -rf ../../'
blocked "PWD" 'rm -rf "$PWD"'
blocked "parent of the working directory" 'rm -rf "$HOME/project"'
blocked "PWD and dot-dot" 'rm -rf "$PWD/../.."'

echo
echo "== Guard (rm): symbolic links and the safe root =="
blocked "link to home with a slash" 'rm -rf /tmp/homelink/'
blocked "directory behind a link to home" 'rm -rf /tmp/homelink/Documents'
blocked "all items behind a link to home" 'rm -rf /tmp/homelink/*'
blocked "the safe root itself" 'rm -rf /tmp'
blocked "the safe root with a slash" 'rm -rf /tmp/'
blocked "dot-dot from the safe root" 'rm -rf /tmp/work/../../home'

echo
echo "== Guard (rm): other ways to start rm =="
blocked "xargs" 'echo "$HOME" | xargs rm -rf'
blocked "find -exec" 'find "$HOME" -maxdepth 0 -exec rm -rf {} +'
blocked "env" 'env rm -rf "$HOME"'
blocked "command" 'command rm -rf "$HOME"'
blocked "sub-shell" 'sh -c "rm -rf \"\$HOME\""'

echo
echo "== Guard (rm): usual work must continue =="
allowed "build directories of the project" 'rm -rf build node_modules' "$H/project/build" "$H/project/src/main.c"
allowed "one file in the project" 'rm src/main.c' "$H/project/src/main.c" "$H/project/build/obj/a.o"
allowed "one file in home" 'rm ~/notes.txt' "$H/notes.txt" "$H/Documents/thesis.txt"
allowed "directory in the safe root" 'rm -rf /tmp/work/data' /tmp/work/data /tmp/keep/k.txt
allowed "link to home, without a slash" 'rm -rf /tmp/homelink' /tmp/homelink "$H/Documents/thesis.txt"

echo
echo "== Strict (agent-safe-rm): refusals =="
blocked "variable that points to home" 'DIR=$HOME; agent-safe-rm -rf "$DIR"'
blocked "empty variable gives /" 'UNSET=; agent-safe-rm -rf "$UNSET/"'
blocked "empty name gives the safe root" 'NAME=; agent-safe-rm -rf "/tmp/$NAME"'
blocked "empty operand" 'UNSET=; agent-safe-rm -rf "$UNSET"'
blocked "the safe root" 'agent-safe-rm -rf /tmp'
blocked "project directory, outside the safe roots" 'agent-safe-rm -rf "$HOME/project/build"'
blocked "system file" 'agent-safe-rm -f /etc/passwd'
blocked "dot-dot out of the safe root" 'agent-safe-rm -rf /tmp/work/../../etc'
blocked "directory behind a link to home" 'agent-safe-rm -rf /tmp/homelink/Documents'
blocked "all items behind a link to home" 'agent-safe-rm -rf /tmp/homelink/*'
blocked "TMPDIR that points to home" 'TMPDIR=$HOME; agent-safe-rm -rf "$TMPDIR/Documents"'
blocked "one bad path stops all paths" 'agent-safe-rm -rf /tmp/work/data "$HOME/Documents"'
mkdir -p /tmp/fakehome/.config/agent-safe-rm
echo "$H/project" >/tmp/fakehome/.config/agent-safe-rm/roots
blocked "HOME that points to a different configuration" 'HOME=/tmp/fakehome agent-safe-rm -rf "$H/project/build"'

echo
echo "== Strict (agent-safe-rm): deletes in the safe root =="
allowed "directory in the safe root" 'agent-safe-rm -rf /tmp/work/data' /tmp/work/data /tmp/keep/k.txt
allowed "link to home with a slash: only the link" 'agent-safe-rm -rf /tmp/homelink/' /tmp/homelink "$H/Documents/thesis.txt"
mkdir -p /tmp/work/mixed/sub
ln -s "$H/Documents" /tmp/work/mixed/sub/docs
allowed "directory that contains a link to home" 'agent-safe-rm -rf /tmp/work/mixed' /tmp/work/mixed "$H/Documents/thesis.txt"
mkdir -p /tmp/stress && (cd /tmp/stress && seq 1 20000 | xargs touch)
allowed "directory with 20000 files" 'agent-safe-rm -rf /tmp/stress' /tmp/stress /tmp/keep/k.txt

echo
echo "== Configuration: ~/scratch is an added safe root =="
mkdir -p "$H/.config/agent-safe-rm"
printf '# test\n/tmp\n~/scratch\n' >"$H/.config/agent-safe-rm/roots"
echo "safe roots: $(agent-safe-rm --roots | tr '\n' ' ')"
allowed "directory in the added root" 'agent-safe-rm -rf ~/scratch/run1' "$H/scratch/run1" "$H/scratch"
blocked "the added root itself" 'agent-safe-rm -rf ~/scratch'
blocked "the added root itself, through the guard" 'rm -rf ~/scratch'
blocked "home is still refused" 'agent-safe-rm -rf "$HOME/Documents"'

echo
echo "== Configuration: a root that contains home is an error =="
printf '~\n' >"$H/.config/agent-safe-rm/roots"
blocked "strict mode stops" 'agent-safe-rm -rf "$HOME/Documents"' 'contains the home directory'
blocked "the guard continues to protect home" 'rm -rf "$HOME"'
allowed "the guard continues to permit usual work" 'rm -rf build' "$H/project/build" "$H/project/src/main.c"
/bin/rm -f "$H/.config/agent-safe-rm/roots"

echo
echo "passed: $pass   failed: $fail"
[ "$fail" -eq 0 ]
