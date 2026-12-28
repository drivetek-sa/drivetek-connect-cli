# Drivetek Connect CLI

Drivetek's fork of the upstream CLI ([fosrl/cli](https://github.com/fosrl/cli),
AGPL-3.0, © Fossorial, Inc.) for Drivetek's self-hosted server at
`connect.aloqaili.xyz`. The binary is `drivetek-connect`. The `drivetek` branch
carries the Drivetek commits on top of upstream; `main` follows upstream. The
desktop, Android and Apple apps are the sibling forks
`drivetek-connect-desktop`, `drivetek-connect-android` and
`drivetek-connect-apple`; the umbrella repository `drivetek-connect` holds what
they share, and its `NAMING.md` is the naming contract this fork follows.

Licensed under the AGPL-3.0 (`LICENSE`); no "Based on Pangolin" line (owner, 18 Dec 2026).

## What differs from upstream

- No upstream name is left except what the license, the stock server's
  protocol or the upstream libraries define (see "What keeps upstream names").
  It installs beside the stock CLI rather than over it:

  | | Upstream | Drivetek |
  |---|---|---|
  | Go module | `github.com/fosrl/cli` | `github.com/t1nk333r/drivetek-connect-cli` |
  | Binary, command | `pangolin`, `pangolin.exe` | `drivetek-connect`, `drivetek-connect.exe` |
  | Release assets | `pangolin-cli_<os>_<arch>[.exe]`, `pangolin-cli_windows_installer.msi` | `drivetek-connect_<os>_<arch>[.exe]`, `drivetek-connect_windows_installer.msi`, `SHA256SUMS` |
  | Environment | `PANGOLIN_*` | `DRIVETEK_CONNECT_*` (no fallback to the old names) |
  | User config, logs, state | `~/.config/pangolin`, `pangolin-update-check.json` | `~/.config/drivetek-connect-cli`, `drivetek-connect-cli-update-check.json` |
  | System config (Linux: service env files, fingerprint) | `/etc/pangolin` | `/etc/drivetek-connect-cli` |
  | System logs | `/var/log/pangolin` (macOS), `%ProgramData%\pangolin\logs` | `/var/log/drivetek-connect-cli`, `%ProgramData%\drivetek-connect-cli\logs` |
  | Its own services | `pangolin-site`, `pangolin-client` | `drivetek-connect-cli-site`, `drivetek-connect-cli-client` |
  | macOS launchd labels | `net.pangolin.<name>` | `sa.drivetek.connect.cli.<name>` |
  | Its own Windows pipe | `\\.\pipe\pangolin-client` | `\\.\pipe\drivetek-connect-cli-client` |
  | Hidden service-host commands | `__pangolin-service-host[-olm]` | `__drivetek-connect-service-host[-olm]` |
  | Windows MSI | "Pangolin CLI" by Fossorial, `Software\Fossorial\PangolinCLI`, `pangolin-cli.wxs` | "Drivetek Connect CLI" by Drivetek, `Software\Drivetek\DrivetekConnectCLI`, `drivetek-connect-cli.wxs`, new UpgradeCode and component GUIDs |
  | Temp files | `pangolin-ssh-key-*`, `pangolin-cli-update-*` | `drivetek-connect-cli-ssh-key-*`, `drivetek-connect-cli-update-*` |
  | Default tunnel interface | `pangolin` | `drivetek-cli` (the desktop app's is `Drivetek`) |
  | Docker image | `fosrl/pangolin-cli` | `ghcr.io/drivetek-sa/drivetek-connect-cli`, built locally only (`make docker-build`), never published |
  | Codex provider (`configure codex`) | `pangolin`, `PANGOLIN_API_KEY` | `drivetek-connect`, `DRIVETEK_CONNECT_API_KEY` |

  Environment variables the CLI reads: `DRIVETEK_CONNECT_CLIENT_ID`,
  `DRIVETEK_CONNECT_CLIENT_SECRET`, `DRIVETEK_CONNECT_ENDPOINT`,
  `DRIVETEK_CONNECT_ORG` (machine client), `DRIVETEK_CONNECT_SSH_BINARY`,
  `DRIVETEK_CONNECT_SCP_BINARY`, `DRIVETEK_CONNECT_CLI_<KEY>` (any config
  key, e.g. `DRIVETEK_CONNECT_CLI_LOG_LEVEL`), and internally
  `DRIVETEK_CONNECT_SUBPROCESS`, `DRIVETEK_CONNECT_CREDENTIALS_FROM_KEYRING`,
  `DRIVETEK_CONNECT_SERVICE_SUPERVISED`.
- Default server `https://connect.aloqaili.xyz`: `drivetek-connect login` offers
  "Drivetek (connect.aloqaili.xyz)" or "Self-hosted" with a URL, where upstream
  offered Pangolin Cloud. The server stopped answering on its earlier name
  `p.aloqaili.xyz` on 19 Dec 2026; a login saved under it has to sign in again
  on `connect.aloqaili.xyz`.
- What the server sees: device-login application name "Drivetek Connect CLI",
  olm agent "Drivetek Connect CLI", HTTP user agent
  `drivetek-connect-cli/<Drivetek version>`. A site (`up site`) still sends
  the agent type `cli`, which the server defines, with the upstream version as
  its agent version.
- Companion mode finds the Drivetek apps (below), not the stock ones.
- `login` tells a claimed code from an expired one. When the code
  disappears after the CLI saw it waiting, `login` says another device used
  it, and that changing the password signs out every other session
  (`errCodeClaimed` in `cmd/auth/login`). Upstream stops on the first "Code not
  found" and calls it expired, which a read replica behind the new code can
  also cause.
- Updates come only from this repository's GitHub releases, checked against
  `SHA256SUMS` (below), never from `static.pangolin.net`, `api.fossorial.io`
  or `fosrl/cli`.
- The MSI and Start-menu icon is the Drivetek "D" (`icons/icon-teal.ico`, from
  the desktop fork) in place of the orange upstream icon.
- CI: `test.yml` vets, tests and cross-builds; `drivetek-release.yml`
  releases. Upstream's Docker Hub/GHCR publishing, cosign, AWS runner and
  DigiCert signing workflow (`cicd.yml`) and the Docker Hub mirror
  (`mirror.yaml`) are gone.

## Companion mode targets

With companion mode on, the CLI signs in with a running Drivetek Connect app's
session. It depends on these names in the other forks (`NAMING.md` is the
contract; a change there changes here):

| OS | App | What the CLI uses |
|---|---|---|
| Linux | desktop 1.5+ (`drivetek-connect-client`) | daemon socket `/run/drivetek-connect-client/manager.sock` (secrets, request byte `S`), tunnel socket `/run/drivetek-connect-client/olm.sock`, accounts `~/.config/drivetek-connect-client/accounts.json`, binary `drivetek-connect-client` on `PATH` (installed check), agent name "Drivetek Connect Linux" |
| Windows | desktop | secrets pipe `\\.\pipe\drivetek-connect-manager-cli-secrets`, tunnel pipe `\\.\pipe\drivetek-connect-olm`, accounts `%LOCALAPPDATA%\DrivetekConnect\accounts.json`, agent name "Drivetek Connect Windows" |
| macOS | Mac app 1.5+ | `~/Library/Application Support/DrivetekConnect/accounts.json` and the `cli.sock` beside it, agent name "Drivetek Connect macOS" |

Upstream's Windows CLI treats `\\.\pipe\pangolin-olm` as the desktop app's
tunnel pipe (its own tunnel listens on `\\.\pipe\pangolin-client`); the same
mapping carries over, so `defaultSocketPath` is the desktop's
`\\.\pipe\drivetek-connect-olm` and the CLI never listens on a
`drivetek-connect-cli-olm` pipe. The Mac app keeps its secrets in its own
Keychain and app group (`group.sa.drivetek.connect`) and hands them over
`cli.sock`; the CLI reads neither directly. The "1.5 or later" the CLI names
in its hints is the release in which the apps moved to these names.

## Updates

- `drivetek-connect update` (Linux, macOS) asks GitHub for the latest
  published release of `drivetek-sa/drivetek-connect-cli`, downloads
  `drivetek-connect_<os>_<arch>` and `SHA256SUMS`, checks the binary against
  it and renames it over the running binary (run it with sudo when the binary
  is in `/usr/local/bin`). On Windows it downloads and checks
  `drivetek-connect_windows_installer.msi` the same way and starts it.
  `--force` reinstalls the latest even when it isn't newer.
- Commands check for a newer release at most every 12 hours
  (`disable_update_check` turns it off) and print a hint; a `dev` build never
  checks.
- `get-cli.sh` installs or updates from the same releases (the latest, or
  `--version 1.5`) and refuses a download that `SHA256SUMS` doesn't list or
  match:
  `curl -fsSL https://raw.githubusercontent.com/drivetek-sa/drivetek-connect-cli/drivetek/get-cli.sh | sh`
- A site (`up site`) updates itself: two minutes after start and every six
  hours it looks for a newer release, installs it as above and restarts
  (re-exec on Unix; under the Windows service host it exits and the host
  restarts it). Upstream instead follows the `downloadUrl` the server's
  `POST /api/v1/auth/newt/version` returns for agent `cli`, which the stock
  server points at `fosrl/cli`. This fork still asks the server, but only to
  honor "updates are off" (HTTP 204); the URL is never fetched, and one that
  isn't a release asset of this repository is logged and ignored
  (`cmd/up/site/selfupdate.go`). A `dev` build and the container image
  (`NEWT_SYSTEM_SUBSTRATE=CONTAINER`) don't update.
- Every download goes through `internal/selfupdate`, which refuses any URL
  outside `https://github.com/drivetek-sa/drivetek-connect-cli/releases/download/dtc-cli-*/`.

## Versions

`drivetek-connect version` shows the Drivetek version and the upstream release
this fork is rebased on, "1.5 - 0.24.3", like the other Drivetek apps
(`internal/version`: `Number` from the tag, `Upstream` from `UPSTREAM_VERSION`
through the Makefile). A plain `go build` reports `dev`. The update check
compares `Number` with the release tags. The server sees the upstream version
as the CLI's own (newt agent version, olm client version), as from the stock
CLI; the HTTP user agent carries the Drivetek version.

## Releasing

```sh
git tag dtc-cli-1.5 && git push origin dtc-cli-1.5
```

`drivetek-release.yml` vets and tests, builds
`drivetek-connect_<os>_<arch>[.exe]` for linux amd64, arm64, arm32 (ARMv7),
arm32v6, riscv64, darwin amd64, arm64 and windows amd64 (upstream's set), the
MSI `drivetek-connect_windows_installer.msi` (version `X.Y.0`), writes
`SHA256SUMS`, and publishes the GitHub release "Drivetek Connect CLI 1.5 -
0.24.3", marked latest, which is what installed CLIs and `get-cli.sh` see. A
manual run with "publish" off makes a prerelease that nothing updates to.

- Secrets (optional): `WINDOWS_SIGNING_PFX_B64`, `WINDOWS_SIGNING_PFX_PASSWORD`
  sign the exe and MSI; without them they are unsigned.
- The macOS binaries are not signed or notarized (upstream signed them with
  Fossorial's Developer ID).
- No Linux packages are built; NAMING.md expects a `drivetek-connect` package
  at 1.5 or later that the desktop client recommends.

## Site connectors

A site runs newt inside the CLI. Its flags, environment variables and config
file are newt's own and keep newt's names: `CONFIG_FILE`, `NEWT_ID`/`SITE_ID`,
`NEWT_SECRET`/`SITE_SECRET`, `NEWT_PROVISIONING_KEY`, `PANGOLIN_ENDPOINT`
(newt's variable for the endpoint), `LOG_LEVEL` and the rest. The config file
is newt's JSON (`{"endpoint": ..., "provisioningKey": ...}`, or the `id` and
`secret` newt writes back after provisioning), unchanged from upstream, so a
file the stock CLI or newt wrote works as it is.

```sh
curl -fsSL https://raw.githubusercontent.com/drivetek-sa/drivetek-connect-cli/drivetek/get-cli.sh | sudo sh
sudo mkdir -p /etc/drivetek-connect-cli
sudo install -m 600 /etc/pangolin/site.json /etc/drivetek-connect-cli/site.json
sudo drivetek-connect service install site --config-file /etc/drivetek-connect-cli/site.json
```

That writes `/etc/systemd/system/drivetek-connect-cli-site.service` (runs
`/usr/local/bin/drivetek-connect up site` as root, `Restart=always`) and
`/etc/drivetek-connect-cli/drivetek-connect-cli-site.env` holding
`CONFIG_FILE=/etc/drivetek-connect-cli/site.json`, then enables and starts it.
`drivetek-connect service status site` and `service logs site -f` follow it.
A hand-written unit works the same: `ExecStart=/usr/local/bin/drivetek-connect up site`
with an `EnvironmentFile` that sets `CONFIG_FILE`. Without `CONFIG_FILE` or
`--config-file` the site uses `~/.config/drivetek-connect-cli/site.json` of
the user it runs as (`/root/...` under systemd).

## This device as an exit node

A device can offer itself to its organization as an exit node (the umbrella
repository's `EXIT-NODES.md` is the contract with the server and the other
apps). `select exit-node` is the other side: using one.

- **`exit-node offer|stop|status|remove`** (`cmd/exitnode`) talk to
  `/org/:orgId/drivetek/device-exit-node` as the signed-in user, for this
  device. `offer` saves the credentials the server makes to
  `~/.config/drivetek-connect-cli/exit-node.json` (0600), with the
  organization and exit node they belong to, and asks for new ones when that
  file is missing or is another offer's. `stop` keeps the approval. In companion
  mode the desktop app owns this and the commands refuse. A stock server has no
  such route (404), and our server answers the same for a device it doesn't know
  in that organization; one message covers both. `status` also says when the
  organization has stopped an approved exit node (`allowed` false).
- **`up exit-node`** (`cmd/up/site/exitnode.go`) runs it: the site connector
  with `InternetOnly` set after every flag, variable and file has been read, so
  none of them can turn it off. When the server refuses its credentials (removed,
  device blocked, or replaced), it stops asking, waits for `exit-node offer` to
  write new ones and starts again with those. It needs no account and no root. It refuses to
  start while this device itself uses an exit node.
- **`service install exit-node`** runs that in the background as
  `drivetek-connect-cli-exit-node`, pointed at the credentials file.
- **Internet only.** People who use the exit node reach public addresses and
  nothing else: not this device, its network or what its owner reaches through
  the tunnel. The connector on the device enforces it, not the server; see
  `third_party/newt/DRIVETEK-PATCH.md`, which also says how to refresh the
  patched copy.

On a stock server an administrator can create a site and an "Exit node" private
resource on it by hand and run
`drivetek-connect up exit-node --endpoint ... --id ... --secret ...`.

## Machine enrollment keys

A machine client can enroll itself with a machine enrollment key instead of
an ID and secret an admin copied over. An org admin makes the key on the
server's Enrollment Keys page (Clients → Enrollment Keys), choosing the
roles its machine clients hold. This needs Drivetek's server, which has the
route `POST /api/v1/drivetek/client/enroll`; a stock server answers 404.

```sh
sudo drivetek-connect up client --endpoint https://connect.example.com \
  --enrollment-key <key>                    # or DRIVETEK_CONNECT_ENROLLMENT_KEY
sudo drivetek-connect service install client --endpoint https://connect.example.com \
  --enrollment-key <key>
```

- **Once per server and key.** Each time a key is presented the server makes
  a new machine client and uses the key once. So the CLI keeps what it gets
  back (the client's olm ID and secret, org, niceId) in
  `machine-enrollments.json` in its config directory, readable only by its
  owner (`internal/enrollment`), and a later run with the same server and key
  reuses it. A file that exists but can't be read stops the run rather than
  enrolling again.
- **`up client`.** `--enrollment-key` stands in for `--id` and `--secret`
  (they can't be combined), needs `--endpoint`, and sets `--org` to the key's
  organization unless one is given. `--enrollment-name` names the client
  (default: the host name). The environment variable is ignored when
  credentials are already given, so the detached subprocess, which gets
  `--id` and `--secret` from its parent, never enrolls again.
- **`service install client`.** Enrolls at install time (or reuses the kept
  client) and writes that client's credentials into the service's
  environment file, as `--id` and `--secret` do. The service itself never
  sees the key.
- **Under sudo** the config directory is the invoking user's (as for the
  rest of the CLI). The credentials file is then root's; if the directory had
  to be made, it's handed back to that user.
- **If saving fails** after the server made the client, the run still
  connects with it and warns that the next run with the key makes another.

## What keeps upstream names

Only what `NAMING.md` allows: `LICENSE` and copyright notices; what the
stock server or protocol defines (API paths, JSON fields, `p_session_token`,
`X-CSRF-Token`, the `cli` agent type, the AI gateway's `pangolin-key-` virtual
API key prefix in `cmd/configure`); and the upstream libraries
`github.com/fosrl/newt` and `github.com/fosrl/olm` with their environment
variables (`PANGOLIN_ENDPOINT`, `NEWT_*`) and their own help text.

## Building by hand

```sh
make build                                  # bin/drivetek-connect, version "dev - 0.24.3"
make go-build-release VERSION=1.5           # every release binary in bin/
go build ./... && go vet ./... && go test ./...
GOOS=windows go build -o /dev/null . && GOOS=darwin go build -o /dev/null .
make docs                                   # regenerate docs/ after changing commands
```

## Rebasing on upstream

Take an upstream release onto `drivetek` as the other forks do (umbrella
`UPSTREAM.md`), then set `UPSTREAM_VERSION`. Expect conflicts in every file
that imports the module (the import path) and in user-visible strings. After
resolving, `git grep -n -i pangolin` should show only the names listed under
"What keeps upstream names"; regenerate `docs/` with `make docs`. When newt
moves, refresh `third_party/newt` as its `DRIVETEK-PATCH.md` says.
