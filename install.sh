#!/bin/sh
# Installs agent-safe-rm from a pre-built binary. Go is not necessary.
#
#   curl -fsSL https://raw.githubusercontent.com/mondaychen/agent-safe-rm/main/install.sh | sh
#
# The script does these steps:
#   1. Downloads the archive for this platform from the GitHub release.
#   2. Makes sure that the SHA-256 checksum of the archive is correct.
#   3. Puts the binary in ~/.local/bin.
#   4. Makes the guard directory ~/.agent-safe-rm/shims, with the links
#      "rm" (the guard) and "agent-safe-rm".
#   5. Asks if it must add the guard directory to the PATH in your shell
#      file (~/.zshrc or ~/.bashrc). This makes the tool active. Without
#      the answer "y", the script does not change shell files.
#
# Settings (environment variables):
#   AGENT_SAFE_RM_VERSION   release to install, for example v0.1.0 (default: latest)
#   AGENT_SAFE_RM_BIN_DIR   directory for the binary (default: ~/.local/bin)
#   AGENT_SAFE_RM_SHIM_DIR  directory for the guard link (default: ~/.agent-safe-rm/shims)
#   AGENT_SAFE_RM_BASE_URL  download address, for a mirror or a test
#   AGENT_SAFE_RM_ADD_TO_PATH  "yes" or "no": the answer to the question
#                           about the PATH, for an install without a terminal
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
	ln -sf "$bin_dir/$NAME" "$shim_dir/$NAME"

	echo
	echo "Installed: $("$bin_dir/$NAME" --version)"
	echo "  binary     : $bin_dir/$NAME"
	echo "  guard      : $shim_dir/rm"
	echo "  safe roots : $("$bin_dir/$NAME" --roots | tr '\n' ' ')"
	echo
	add_to_path
	echo
	echo "Two steps are left. The README describes them:"
	echo "  - Permit the command $NAME in the settings of your agent."
	echo "  - Add the instructions to the instructions file of your agent."
	echo "  https://github.com/$REPO#make-the-tool-active"
}

# shell_file prints the file that sets the PATH for the shell of the user.
shell_file() {
	case ${SHELL##*/} in
	zsh) echo "${ZDOTDIR:-$HOME}/.zshrc" ;;
	bash)
		# On macOS a terminal starts bash as a login shell, which does
		# not read ~/.bashrc.
		if [ "$(uname -s)" = Darwin ]; then echo "$HOME/.bash_profile"; else echo "$HOME/.bashrc"; fi
		;;
	esac
}

manual_path() {
	echo "The tool is not active yet. To make it active, put the guard directory"
	echo "first in the PATH of the shell that your agent uses, for example with"
	echo "this line at the end of your shell file:"
	echo "  $path_line"
}

# add_to_path asks the question and, for the answer "y", adds one line to
# the end of the shell file. A line at the end puts the guard first.
add_to_path() {
	path_line="export PATH=\"$shim_dir:\$PATH\" # $NAME"
	file=$(shell_file)
	if [ -z "$file" ]; then
		echo "The shell ${SHELL:-unknown} is not known to this script."
		manual_path
		return
	fi
	if [ -f "$file" ] && grep -q -F "$shim_dir:" "$file"; then
		echo "$file already puts the guard directory in the PATH. No change."
		return
	fi

	answer=${AGENT_SAFE_RM_ADD_TO_PATH:-}
	if [ -z "$answer" ]; then
		echo "Make the tool active? This adds one line to the end of $file:"
		echo "  $path_line"
		echo "Then rm is the guard in your new shells and in the agents that you start"
		echo "from them. The guard applies to your own rm commands too."
		printf "Add the line? [y/N] "
		# With "curl ... | sh" the standard input is the script, thus the
		# answer comes from the terminal.
		if [ -t 0 ]; then
			read -r answer || answer=
		elif (: </dev/tty) 2>/dev/null; then
			read -r answer </dev/tty || answer=
		else
			echo
			echo "No terminal is available for the answer."
			answer=no
		fi
	fi
	case $answer in
	y | Y | yes | YES | Yes)
		printf '\n%s\n' "$path_line" >>"$file"
		echo "Added the line to $file. Open a new terminal, then start your agent from it."
		;;
	*)
		echo "$file is not changed."
		manual_path
		;;
	esac
}

# The call is on the last line. Thus a download that stops in the middle
# does not run a part of the script.
main "$@"
