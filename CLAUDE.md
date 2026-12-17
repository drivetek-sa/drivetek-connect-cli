# Drivetek Connect CLI

One Go codebase (module `github.com/t1nk333r/drivetek-connect-cli`) builds the
`drivetek-connect` CLI for Linux, macOS and Windows: machine client (`up`,
olm), site connector (`up site`, newt embedded as a library), SSH/SCP, and
background services (`service install site|client`). It is Drivetek's fork of
`fosrl/cli`; the `drivetek` branch carries the Drivetek commits.

**Read `DRIVETEK.md` before changing anything non-trivial**: what differs from
upstream, the companion-mode names it shares with the other forks, updates,
versions and releasing. The umbrella repository's `NAMING.md`
(`../drivetek-connect/NAMING.md` on luna) is the naming contract.

## Build and check

```sh
make build                                   # bin/drivetek-connect
go build ./... && go vet ./... && go test ./...
GOOS=windows go vet ./... && GOOS=darwin go vet ./...
GOOS=windows go build -o /dev/null . && GOOS=darwin GOARCH=arm64 go build -o /dev/null .
make go-build-release VERSION=1.5            # all release binaries in bin/
make docs                                    # after changing any command or flag
sh scripts/test-get-cli.sh                   # installer platform detection
```

Always check Windows and macOS still compile after touching shared code. CI
(`.github/workflows/test.yml`) runs the vet, tests and cross-builds above.

## Rules that are easy to break

- No "Pangolin" name outside what `NAMING.md`'s "What stays" allows: license
  and attribution, what the stock server defines (API paths, JSON fields,
  `p_session_token`, the `cli` agent type, the `pangolin-key-` prefix), and the
  upstream libraries `fosrl/newt` and `fosrl/olm` (including their environment
  variables such as `PANGOLIN_ENDPOINT` and `CONFIG_FILE`). Check with
  `git grep -n -i pangolin`.
- The CLI's own environment variables are `DRIVETEK_CONNECT_*`, with no
  fallback to `PANGOLIN_*`.
- Companion mode depends on names the desktop and Apple forks own (sockets,
  pipes, folders, agent names in `internal/companion` and `internal/olm`).
  Change them only together with `NAMING.md` and those forks.
- Updates download only release assets of `drivetek-sa/drivetek-connect-cli`,
  checked against `SHA256SUMS` (`internal/version/release.go`,
  `internal/selfupdate`). Never follow a server-sent download URL.
- Per-OS code goes in `*_windows.go` / `*_unix.go` / `*_linux.go` /
  `*_darwin.go` with the same function names on each side.
- Run the binary with a throwaway `HOME` when testing (`HOME=$(mktemp -d)`):
  it writes `~/.config/drivetek-connect-cli`.
- Don't commit, push, tag or post on GitHub unless asked, and never post to
  upstream (`fosrl/*`).
- Release tags are `dtc-cli-X.Y` (the Drivetek version all the apps share).
  The version is stamped from the tag via `-ldflags`; a plain build reports
  `dev`.
