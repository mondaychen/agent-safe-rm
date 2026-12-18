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

The script puts the binary in `~/.local/bin` and makes the guard link
`~/.agent-safe-rm/shims/rm`. It does not change the `PATH` and does not change
shell files. To install a specific release or to use different directories,
set the variables that the start of `install.sh` describes.

You can also download an archive from the
[releases page](https://github.com/mondaychen/agent-safe-rm/releases).

### With Go

Go 1.25 or later is necessary.

```sh
go install github.com/mondaychen/agent-safe-rm@latest
mkdir -p ~/.agent-safe-rm/shims
ln -s "$(go env GOPATH)/bin/agent-safe-rm" ~/.agent-safe-rm/shims/rm
```

### Make the tool active

1. Put `~/.agent-safe-rm/shims` first in the `PATH` of the shell that the
   agent uses. This makes the guard active.
2. Tell the agent, in its instructions file, to use `agent-safe-rm` for
   temporary files.
3. Permit the command `agent-safe-rm` in the settings of the agent.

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
