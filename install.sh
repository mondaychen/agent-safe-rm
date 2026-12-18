#!/bin/sh
# Installs agent-safe-rm from a pre-built binary. Go is not necessary.
#
#   curl -fsSL https://raw.githubusercontent.com/mondaychen/agent-safe-rm/main/install.sh | sh
#
# The script does these steps:
#   1. Downloads the archive for this platform from the GitHub release.
#   2. Makes sure that the SHA-256 checksum of the archive is correct.
#   3. Puts the binary in ~/.local/bin.
#   4. Makes the guard link ~/.agent-safe-rm/shims/rm.
#
# The script does not change the PATH and does not change shell files.
#
# Settings (environment variables):
#   AGENT_SAFE_RM_VERSION   release to install, for example v0.1.0 (default: latest)
#   AGENT_SAFE_RM_BIN_DIR   directory for the binary (default: ~/.local/bin)
#   AGENT_SAFE_RM_SHIM_DIR  directory for the guard link (default: ~/.agent-safe-rm/shims)
#   AGENT_SAFE_RM_BASE_URL  download address, for a mirror or a test
set -eu

REPO=mondaychen/agent-safe-rm
NAME=agent-safe-rm

fail() {
	echo "install.sh: $*" >&2
	exit 1
}

download() { # url, output file
	if command -v curl >/dev/null 2>&1; then
		curl -fsSL -o "$2" "$1"
	elif command -v wget >/dev/null 2>&1; then
		wget -q -O "$2" "$1"
	else
		fail "curl or wget is necessary"
	fi
}

sha256() { # file
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$1" | cut -d ' ' -f 1
	elif command -v shasum >/dev/null 2>&1; then
		shasum -a 256 "$1" | cut -d ' ' -f 1
	else
		fail "sha256sum or shasum is necessary to examine the download"
	fi
}

main() {
	version=${AGENT_SAFE_RM_VERSION:-latest}
	bin_dir=${AGENT_SAFE_RM_BIN_DIR:-$HOME/.local/bin}
	shim_dir=${AGENT_SAFE_RM_SHIM_DIR:-$HOME/.agent-safe-rm/shims}

	case $(uname -s) in
	Darwin) os=darwin ;;
	Linux) os=linux ;;
	*) fail "this operating system is not supported: $(uname -s)" ;;
	esac
	case $(uname -m) in
	x86_64 | amd64) arch=amd64 ;;
	arm64 | aarch64) arch=arm64 ;;
	*) fail "this processor is not supported: $(uname -m)" ;;
	esac

	if [ -n "${AGENT_SAFE_RM_BASE_URL:-}" ]; then
		base=$AGENT_SAFE_RM_BASE_URL
	elif [ "$version" = latest ]; then
		base=https://github.com/$REPO/releases/latest/download
	else
		base=https://github.com/$REPO/releases/download/$version
	fi
	archive=${NAME}_${os}_${arch}.tar.gz

	work=$(mktemp -d)
	[ -n "$work" ] && [ -d "$work" ] || fail "cannot make a temporary directory"
	trap 'rm -rf "$work"' EXIT

	echo "Downloading $base/$archive"
	download "$base/$archive" "$work/$archive" || fail "cannot download $base/$archive"
	download "$base/checksums.txt" "$work/checksums.txt" || fail "cannot download $base/checksums.txt"

	want=$(awk -v f="$archive" '$2 == f || $2 == "*" f { print $1 }' "$work/checksums.txt")
	[ -n "$want" ] || fail "checksums.txt has no entry for $archive"
	got=$(sha256 "$work/$archive")
	[ "$want" = "$got" ] || fail "the checksum of $archive is wrong (want $want, got $got). Nothing was installed."

	tar -xzf "$work/$archive" -C "$work" "$NAME"

	# Copy to a temporary name, then rename. Thus a binary that is in use
	# is replaced in one step.
	mkdir -p "$bin_dir" "$shim_dir"
	cp "$work/$NAME" "$bin_dir/$NAME.new"
	chmod 755 "$bin_dir/$NAME.new"
	mv -f "$bin_dir/$NAME.new" "$bin_dir/$NAME"
	ln -sf "$bin_dir/$NAME" "$shim_dir/rm"

	echo
	echo "Installed: $("$bin_dir/$NAME" --version)"
	echo "  binary     : $bin_dir/$NAME"
	echo "  guard link : $shim_dir/rm"
	echo "  safe roots : $("$bin_dir/$NAME" --roots | tr '\n' ' ')"
	echo
	case ":$PATH:" in
	*":$bin_dir:"*) ;;
	*) echo "Add $bin_dir to your PATH to use the command $NAME." ;;
	esac
	echo "The guard is not active yet. To make it active for an agent, put"
	echo "$shim_dir first in the PATH of the shell that the agent uses."
}

# The call is on the last line. Thus a download that stops in the middle
# does not run a part of the script.
main "$@"
