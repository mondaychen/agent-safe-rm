# agent-safe-rm

A delete tool for coding agents. It prevents the accident where an agent runs
`rm -rf "$DIR"` and `$DIR` is the home directory. It also lets the agent delete
temporary files without a permission prompt.

The tool examines the real paths when the command runs, after the shell
expands the variables. A check on the command text cannot do this.

## The two modes

One binary has two modes. The name that starts the binary selects the mode.

| Name | Mode | Policy |
| --- | --- | --- |
| `agent-safe-rm` | Strict | Deletes only inside the safe roots. Refuses all other paths. |
| `rm` (a symbolic link to the binary) | Guard | Refuses catastrophic targets. Sends all other commands to the real `rm`. |

### Strict mode

```sh
agent-safe-rm -rf /tmp/my-test-data
```

- Each path must be inside a safe root. A safe root itself is refused.
- If one path is refused, the command deletes nothing.
- The delete is permanent. The files do not go to the trash.
- The options are `-r`, `-f`, `-v`, `-d`, `-n` (dry run), and `--roots`.

Because this mode cannot delete outside the safe roots, you can give the agent
permanent permission to run it.

### Guard mode

The guard refuses a target that is one of these:

- The root of the file system, or a top-level directory such as `/usr`.
- The home directory, a parent of it, or a top-level directory in it.
- The current working directory, or a parent of it.
- A safe root itself, or a parent of a safe root.

The guard lets all other targets through, for example `rm -rf node_modules`.
The usual permission prompt of the agent still applies to them.

## Safe roots

The file `~/.config/agent-safe-rm/roots` gives the safe roots, with one
absolute path on each line:

```
# Lines that start with "#" are comments.
/tmp
~/scratch
```

- Without this file, the safe root is `/tmp`.
- A root that contains the home directory is an error.
- A root that does not exist is ignored.
- Environment variables cannot change the roots.

To see the roots that are in effect, run `agent-safe-rm --roots`.

## Installation

### With the install script

Go is not necessary. The script downloads a pre-built binary for macOS or
Linux (Intel or ARM) and makes sure that its SHA-256 checksum is correct:

```sh
curl -fsSL https://raw.githubusercontent.com/mondaychen/agent-safe-rm/main/install.sh | sh
```

The script puts the binary in `~/.local/bin` and makes the guard directory
`~/.agent-safe-rm/shims`. Then it asks if it must add the guard directory to
the `PATH` in your shell file (`~/.zshrc` or `~/.bashrc`). If you answer "y",
the tool is active in your new shells. Without this answer, the script does
not change shell files. To give the answer in advance, set
`AGENT_SAFE_RM_ADD_TO_PATH` to `yes` or `no`.

To install a specific release or to use different directories, set the
variables that the start of `install.sh` describes.

You can also download an archive from the
[releases page](https://github.com/mondaychen/agent-safe-rm/releases).

### With Go

Go 1.25 or later is necessary.

```sh
go install github.com/mondaychen/agent-safe-rm@latest
mkdir -p ~/.agent-safe-rm/shims
ln -s "$(go env GOPATH)/bin/agent-safe-rm" ~/.agent-safe-rm/shims/rm
ln -s "$(go env GOPATH)/bin/agent-safe-rm" ~/.agent-safe-rm/shims/agent-safe-rm
```

## Make the tool active

There are three steps. The install script can do the first step for you.

### 1. Put the guard directory first in the PATH

Add this line to the end of your shell file, for example `~/.zshrc`:

```sh
export PATH="$HOME/.agent-safe-rm/shims:$PATH"
```

Then open a new terminal and start your agent from it. In that terminal, and
in the agents that you start from it, `rm` is the guard and `agent-safe-rm`
is available. The guard applies to your own `rm` commands too.

To make the guard inactive, remove the line.

### 2. Permit the command in the settings of the agent

Because `agent-safe-rm` deletes only inside the safe roots, you can let the
agent run it without a prompt.

For Claude Code, add this rule to `~/.claude/settings.json`:

```json
{
  "permissions": {
    "allow": ["Bash(agent-safe-rm *)"]
  }
}
```

For other agents, add `agent-safe-rm` to the list of permitted commands in
the settings of the agent.

Do not permit `rm` in the same way. The guard refuses only the catastrophic
targets, thus the usual prompt for `rm` is still necessary.

### 3. Tell the agent to use the tool

Add the text from the next section to the instructions file of the agent.

### Claude Code has its own check for rm

Recent versions of Claude Code have a built-in check for `rm` that refuses
the home directory and the system directories. The two checks work together:
the built-in check runs first, then it passes the command to this guard. This
tool adds the safe roots, the command without a prompt, and more protected
targets, for example the parents of the working directory.

## Instructions for the agent

Copy this text into the instructions file of your agent, for example
`CLAUDE.md` or `AGENTS.md`:

```markdown
## Deleting files

- To delete temporary files, use `agent-safe-rm` and not `rm`. Example:
  `agent-safe-rm -rf /tmp/my-test-data`. It deletes only inside the safe
  roots. Run `agent-safe-rm --roots` to see them.
- Put scratch data and test output in a safe root, so that you can delete
  them without approval.
- Use `rm` only for files outside the safe roots, such as build output in
  the project.
- If `agent-safe-rm` or `rm` prints "refused", stop and ask the user. Do not
  try a different command such as `/bin/rm`, `find -delete`, or a script.
```

## How the path check works

1. The tool resolves symbolic links and `..` in the parent directory of each
   path, in the same way as the kernel.
2. The tool does not follow the last component. As with `rm`, a symbolic link
   is removed and its target is not.
3. Strict mode does each delete through `os.Root` of Go. Thus the operating
   system refuses an operation that escapes the safe root, also when a path
   changes between the check and the delete.

## Limits

- This tool prevents accidents. It is not a security boundary.
- The guard sees only `rm`. It does not see `/bin/rm`, `find -delete`,
  `git clean`, or a delete from a script.
- The path comparison is case-sensitive. On a file system that ignores case,
  a path with a different case is not recognized. Strict mode then refuses the
  path. The guard can let it through.
- Windows is not supported.

## Development

```sh
go test ./...
go build .
```

To make a release, push a version tag. A GitHub workflow runs the tests,
builds the archives, and makes the release:

```sh
git tag v0.1.0
git push origin v0.1.0
```

The end-to-end test runs the dangerous commands for real, in a container. It
installs the guard, runs commands such as `rm -rf "$HOME"`, and makes sure
that no file is deleted:

```sh
docker build -f e2e/Dockerfile -t agent-safe-rm-e2e .
docker run --rm --user agent agent-safe-rm-e2e
docker run --rm --user root agent-safe-rm-e2e
```

Add `--build-arg BASE=alpine:latest` to the build to test with the `rm` of
BusyBox. Do not run `e2e/dangerous.sh` outside a container.
