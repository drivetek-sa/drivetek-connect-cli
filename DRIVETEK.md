# Drivetek Connect CLI

Drivetek's fork of the upstream CLI ([fosrl/cli](https://github.com/fosrl/cli),
AGPL-3.0, © Fossorial, Inc.) for Drivetek's self-hosted server at
`p.aloqaili.xyz`. The binary is `drivetek-connect`. The `drivetek` branch
carries the Drivetek commits on top of upstream; `main` follows upstream. The
desktop, Android and Apple apps are the sibling forks
`drivetek-connect-desktop`, `drivetek-connect-android` and
`drivetek-connect-apple`; the umbrella repository `drivetek-connect` holds what
they share, and its `NAMING.md` is the naming contract this fork follows.

Based on Pangolin by Fossorial, Inc., AGPL-3.0 (<https://github.com/fosrl/cli>).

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
  | Its own Windows pipe | `\\.\pipe\pangolin-client` | `\\.\pipe\ProtectedPrefix\Administrators\DrivetekConnectCLI\client` (before: `\\.\pipe\drivetek-connect-cli-client`) |
  | Hidden service-host commands | `__pangolin-service-host[-olm]` | `__drivetek-connect-service-host[-olm]` |
  | Windows MSI | "Pangolin CLI" by Fossorial, `Software\Fossorial\PangolinCLI`, `pangolin-cli.wxs` | "Drivetek Connect CLI" by Drivetek, `Software\Drivetek\DrivetekConnectCLI`, `drivetek-connect-cli.wxs`, new UpgradeCode and component GUIDs |
  | Temp files | `pangolin-ssh-key-*`, `pangolin-cli-update-*` | `drivetek-connect-cli-ssh-key-*`, `drivetek-connect-cli-update-*` |
  | Default tunnel interface | `pangolin` | `drivetek-cli` (the desktop app's is `Drivetek`) |
  | Docker image | `fosrl/pangolin-cli` | `ghcr.io/t1nk333r/drivetek-connect-cli`, built locally only (`make docker-build`), never published |
  | Codex provider (`configure codex`) | `pangolin`, `PANGOLIN_API_KEY` | `drivetek-connect`, `DRIVETEK_CONNECT_API_KEY` |

  Environment variables the CLI reads: `DRIVETEK_CONNECT_CLIENT_ID`,
  `DRIVETEK_CONNECT_CLIENT_SECRET`, `DRIVETEK_CONNECT_ENDPOINT`,
  `DRIVETEK_CONNECT_ORG` (machine client), `DRIVETEK_CONNECT_SSH_BINARY`,
  `DRIVETEK_CONNECT_SCP_BINARY`, `DRIVETEK_CONNECT_CLI_<KEY>` (any config
  key, e.g. `DRIVETEK_CONNECT_CLI_LOG_LEVEL`), and internally
  `DRIVETEK_CONNECT_SUBPROCESS`, `DRIVETEK_CONNECT_CREDENTIALS_FROM_KEYRING`,
  `DRIVETEK_CONNECT_SERVICE_SUPERVISED`.
- Default server `https://p.aloqaili.xyz`: `drivetek-connect login` offers
  "Drivetek (p.aloqaili.xyz)" or "Self-hosted" with a URL, where upstream
  offered Pangolin Cloud.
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
  `SHA256SUMS` and its signify signature (below), never from
  `static.pangolin.net`, `api.fossorial.io` or `fosrl/cli`.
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
| Windows | desktop | secrets pipe `\\.\pipe\ProtectedPrefix\Administrators\DrivetekConnect\manager-cli-secrets`, tunnel pipe `\\.\pipe\ProtectedPrefix\Administrators\DrivetekConnect\olm` (only administrators and SYSTEM can create pipes there; the older `\\.\pipe\drivetek-connect-manager-cli-secrets` and `\\.\pipe\drivetek-connect-olm` are tried only when these don't exist), accounts `%LOCALAPPDATA%\DrivetekConnect\accounts.json`, agent name "Drivetek Connect Windows" |
| macOS | Mac app 1.5+ | `~/Library/Application Support/DrivetekConnect/accounts.json` and the `cli.sock` beside it, agent name "Drivetek Connect macOS" |

Upstream's Windows CLI treats `\\.\pipe\pangolin-olm` as the desktop app's
tunnel pipe (its own tunnel listens on `\\.\pipe\pangolin-client`); the same
mapping carries over, so `defaultSocketPath` is the desktop's tunnel pipe and the CLI never listens on a
`drivetek-connect-cli-olm` pipe. The Mac app keeps its secrets in its own
Keychain and app group (`group.sa.drivetek.connect`) and hands them over
`cli.sock`; the CLI reads neither directly. The "1.5 or later" the CLI names
in its hints is the release in which the apps moved to these names.

## Updates

- `drivetek-connect update` (Linux, macOS) asks GitHub for the latest
  published release of `t1nk333r/drivetek-connect-cli`, downloads
  `SHA256SUMS` and `SHA256SUMS.sig`, checks the signature against the release
  key built into the CLI (`releasePublicKey` in
  `internal/selfupdate/signify.go`) and that `SHA256SUMS` names that release
  (its `# release dtc-cli-X.Y` line), then downloads
  `drivetek-connect_<os>_<arch>`, checks it against `SHA256SUMS` and renames
  it over the running binary (run it with sudo when the binary
  is in `/usr/local/bin`). On Windows it downloads and checks
  `drivetek-connect_windows_installer.msi` the same way and starts it.
  `--force` reinstalls the latest even when it isn't newer.
- Commands check for a newer release at most every 12 hours
  (`disable_update_check` turns it off) and print a hint; a `dev` build never
  checks.
- **While `releasePublicKey` is empty, the CLI installs no update at all**:
  `update` fails with "self-update is disabled until a release signing key is
  configured", and a site logs that a newer version is available and keeps
  running the one it has. Install by hand meanwhile (`get-cli.sh`, the MSI).
  A `SHA256SUMS` from the same release only proves the download is intact:
  whoever can change the release's assets can change both. Releases from
  before the key carry no signature, so a CLI with the key never installs
  one of them. The release workflow fails while the key is empty, so no
  published build is stuck without one (see "Release signing key").
- `get-cli.sh` installs or updates from the same releases (the latest, or
  `--version 1.5`) and refuses a download that `SHA256SUMS` doesn't list or
  match. It doesn't check the signature (it would need signify on the
  machine); it is fetched from the `drivetek` branch over HTTPS, so it is as
  trustworthy as that branch:
  `curl -fsSL https://raw.githubusercontent.com/t1nk333r/drivetek-connect-cli/drivetek/get-cli.sh | sh`
- Run as root (`| sudo sh`), or when it needs sudo for the folder,
  `get-cli.sh` copies the binary in with `install -m 0755 -o root -g root`
  (`wheel` on macOS), so it belongs to root rather than to the user who
  downloaded it. An install as yourself (a folder you can write, such as
  `~/bin`, or `$HOME/bin` on Windows) works for your own use, and the script
  warns that services won't run it.
- macOS with Homebrew on Intel, where `/usr/local/bin` belongs to the user:
  without `--path`, `get-cli.sh` installs the root-owned copy in
  `/usr/local/libexec/drivetek-connect/drivetek-connect` (or
  `/opt/drivetek-connect/bin` when a folder above that isn't root's; missing
  folders are created root:wheel 0755), with sudo, and links
  `/usr/local/bin/drivetek-connect` to it. `service install` registers the
  link's target, which the user can't change; repointing the link changes
  only what the user runs. `drivetek-connect update` then needs sudo, as it
  replaces the target.
- Windows: a copy in a user folder (what `get-cli.sh` installs under Git
  Bash) runs neither `service install` nor `up`, which on Windows runs the
  tunnel as a temporary client service; both need the MSI's Program Files
  copy. The script says so.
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
  outside `https://github.com/t1nk333r/drivetek-connect-cli/releases/download/dtc-cli-*/`.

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
`SHA256SUMS` (headed `# release dtc-cli-X.Y`), signs it as
`SHA256SUMS.sig`, and publishes the GitHub release "Drivetek Connect CLI 1.5 -
0.24.3", marked latest, which is what installed CLIs and `get-cli.sh` see. A
manual run with "publish" off makes a prerelease that nothing updates to;
start it from the tag ("Use workflow from" → `dtc-cli-X.Y`, or
`gh workflow run drivetek-release.yml --ref dtc-cli-X.Y -f tag=dtc-cli-X.Y`),
or the `release` environment refuses its signing jobs.

- What the workflow checks: it builds only `refs/tags/dtc-cli-X.Y`, never a
  branch of the same name (actions/checkout would prefer the branch); the
  first job takes the tag's commit from `git ls-remote --tags` and every job
  checks it built that commit, and a push run must be the tag push itself.
  setup-go runs without the Actions cache. The Windows exe is built (no
  secrets), signed (`windows-sign-exe`, `release` environment), packed into
  the MSI by WiX (`windows-msi`, no secrets) and the MSI signed
  (`windows-sign-msi`, `release`), each on its own runner, so WiX and what
  it downloads never share a machine with the certificate. Each job that
  uploads an artifact records its files' SHA-256 as a job output
  (`scripts/artifact-sums.sh`), and the next job downloads it by exact name
  and checks it against that output (`scripts/verify-artifact.sh`). Unlike
  the desktop's, `windows-sign-msi` doesn't read the MSI's tables before
  signing it, so a compromised WiX job can still get its MSI signed.
- Secrets, all in the `release` environment (Settings → Environments →
  release), never as repository secrets, which a workflow on any branch can
  read:
  - `RELEASE_SIGNING_KEY` (required): the signify secret key (below).
  - `WINDOWS_SIGNING_PFX_B64`, `WINDOWS_SIGNING_PFX_PASSWORD` (optional) sign
    the exe and MSI; without them they are unsigned.
- Settings to check by hand (the workflow can't enforce them): the
  `release` environment's "Deployment branches and tags" allows only tags
  matching `dtc-cli-*`; add yourself as a required reviewer there (each
  release then asks three times: `windows-sign-exe`, `windows-sign-msi`,
  `release`); a tag ruleset for `dtc-cli-*` restricts creating, updating and
  deleting release tags to you; and no copies of the secrets are left under
  Repository secrets.

### Release signing key

Installed CLIs install only releases whose `SHA256SUMS.sig` verifies against
`releasePublicKey` in `internal/selfupdate/signify.go`. Until it is set, they
install no update at all, and `drivetek-release.yml` fails at "Sign
SHA256SUMS". To set it up, once:

1. On a trusted machine with signify (`signify-openbsd` on Debian/Ubuntu and
   Arch, `signify` on OpenBSD and macOS Homebrew), make a key pair without a
   passphrase (the workflow can't type one):
   `signify-openbsd -G -n -c "Drivetek Connect CLI release" -p drivetek-connect-cli-release.pub -s drivetek-connect-cli-release.sec`
2. Back up the `.sec` file offline. Without it no installed CLI accepts
   another update, and a new key needs every copy reinstalled by hand.
3. Add the whole `.sec` file (both lines) as the secret
   `RELEASE_SIGNING_KEY` of the `release` environment:
   `gh secret set RELEASE_SIGNING_KEY --env release < drivetek-connect-cli-release.sec`
4. Set `releasePublicKey` to the second line of the `.pub` file (the base64
   one, starting `RW`) and record it here; `go test ./internal/selfupdate`
   checks its form.
5. Release. CLIs from before the key update to it as before (they check only
   `SHA256SUMS`); from then on every update needs a valid signature. Copies
   built while the key was empty never install updates: reinstall those by
   hand (only `dev`/local builds, since the workflow refuses to release
   without the key).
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
curl -fsSL https://raw.githubusercontent.com/t1nk333r/drivetek-connect-cli/drivetek/get-cli.sh | sudo sh
sudo mkdir -p /etc/drivetek-connect-cli
sudo install -m 600 /etc/pangolin/site.json /etc/drivetek-connect-cli/site.json
sudo drivetek-connect service install site --config-file /etc/drivetek-connect-cli/site.json
```

`service install` refuses a binary that a user other than root could change:
the file and every folder above it must belong to root and not be writable
by group or others. One folder above it may be a sticky store writable by a
system group (`nixbld`, `wheel`, `admin`, `root`) but not by others, like
`/nix/store` (root:nixbld 1775), when everything below it on the path passes
the strict check: the sticky bit stops the group renaming or removing what
root owns there (`checkRootOnlyPath`, `internal/svcmgr/exelocation_unix.go`).
(On Windows: inside Program Files, as the MSI installs it,
owned by and writable only by SYSTEM, Administrators or TrustedInstaller,
including its folder's other files such as `wintun.dll`.) The service runs
that binary as root or SYSTEM, so a copy the user owns would hand them root.
The unit or service is registered with the checked path, symlinks resolved.

That writes `/etc/systemd/system/drivetek-connect-cli-site.service` (runs
`/usr/local/bin/drivetek-connect up site` as root, `Restart=always`) and
`/etc/drivetek-connect-cli/drivetek-connect-cli-site.env` holding
`CONFIG_FILE=/etc/drivetek-connect-cli/site.json`, then enables and starts it.
`drivetek-connect service status site` and `service logs site -f` follow it.
A hand-written unit works the same: `ExecStart=/usr/local/bin/drivetek-connect up site`
with an `EnvironmentFile` that sets `CONFIG_FILE`. Without `CONFIG_FILE` or
`--config-file` the site uses `~/.config/drivetek-connect-cli/site.json` of
the user it runs as (`/root/...` under systemd).

## Patched olm and the tunnel's local access

The CLI builds the desktop fork's patched olm, not upstream's:
`third_party/olm` is a copy of `drivetek-connect-desktop/third_party/olm`
(upstream v1.11.2 plus the fixes listed in `third_party/olm/DRIVETEK-PATCH.md`),
used through `replace github.com/fosrl/olm => ./third_party/olm` in `go.mod`.
Change olm in the desktop fork first, then copy the folder over whole
(without `.git` and `.github`), so the two stay the same; the CLI's newt
(`require` in `go.mod`) wins over the one olm's own `go.mod` names, so run
`go test github.com/fosrl/olm/...` here after a copy.

- The CLI's own tunnel (`up client`, `service install client`) runs olm with
  `RestrictAPI`, an owner and `RestrictAPIOwnerLifecycle`: only root/SYSTEM,
  administrators and the owner can open its API, `/connect` and `/metadata`
  are refused, and `/exit` and `/switch-org` stay for `down`, logout and the
  org switch. Upstream's socket was 0666 and its pipe let Everyone in, so any
  local user could stop the tunnel, or `/disconnect` then `/connect` the
  root/SYSTEM tunnel to their own server. The owner (`TunnelAPIOwner` in
  `internal/olm/owner.go`) is `DRIVETEK_CONNECT_API_OWNER`, which the
  detached `up` exports for its root child and `service install client` puts
  in the service's environment, else the invoking user: `SUDO_UID` or the
  UID on Linux and macOS (none for root itself: root only), the user's SID on
  Windows (none for SYSTEM). Run as root, the CLI takes the invoking user
  from `SUDO_UID`, `PKEXEC_UID` or `DOAS_USER` (looked up by name), first set
  wins; it trusts them only as root, as any user can set them. Linux and macOS: `/var/run/olm.sock` is 0600,
  owned by the owner, and each connection's UID is checked. Windows: the
  pipe moved under `ProtectedPrefix\Administrators`, where only SYSTEM and
  administrators can create it, its DACL is SYSTEM, Administrators and the
  owner, and clients check it is served by SYSTEM (`winpipe.DialSystem`)
  before sending anything. A client service installed by an older CLI has no owner, so after the
  upgrade only root/SYSTEM and administrators reach it: **reinstall the
  client service** (`sudo drivetek-connect service install client ...`, or
  from an elevated prompt on Windows) so its user can run `status` and
  `down` again.
- A tunnel whose socket or pipe refuses this user (EACCES/EPERM, or
  ERROR_ACCESS_DENIED on Windows) counts as running for someone else
  (`olm.Client.State`, `TunnelDenied`): `up` refuses to start a second one
  (under sudo it would replace the first one's socket, leaving that tunnel
  running with none), and `status` and `down` say the tunnel belongs to
  another user or root/SYSTEM, to use sudo or an elevated prompt, and to
  reinstall a client service an older CLI installed. A crashed tunnel's
  leftover `/var/run/olm.sock` also reads as denied to a user; `up` names
  it, to remove as root. `--http-addr`
  still serves the whole API on TCP with no access control (olm restricts
  only its socket or pipe); don't use it on a shared machine.
- Windows service credentials: `DRIVETEK_CONNECT_CLIENT_SECRET` and the
  site's `NEWT_SECRET` stay in the service key's `Environment` value, but the
  key (`HKLM\SYSTEM\CurrentControlSet\Services\<service>`) gets a protected
  SYSTEM and Administrators only DACL before they are written
  (`protectServiceKey`, `internal/svcmgr/secure_windows.go`); the default
  DACL let Users read them. The service host sets it again at each start, so
  services an older CLI installed are fixed when they next start.
- Windows log folder: `%ProgramData%\drivetek-connect-cli` and its `logs`
  are created with a protected DACL (SYSTEM and Administrators full control,
  Users read), and anything there not owned by SYSTEM or Administrators, or
  that is a reparse point or a hard link, is renamed to
  `<name>.untrusted-<time>` before the SYSTEM services write; if that fails
  they don't log to a file. Log files are opened by handle without following
  a reparse point, and uninstall deletes a log only from trusted folders.
  Before, a user could create the folder first and make `logs` a junction, so
  SYSTEM wrote and deleted files wherever it pointed.
- Linux and macOS client log: root writes `client.log` in the invoking
  user's `~/.config/drivetek-connect-cli/logs`; it is opened with
  `O_NOFOLLOW` (0600 when created; upstream 0666 through links), a FIFO, a
  non-regular file or a hard link is refused, and one root creates goes to
  the owner when they own the folder, so `drivetek-connect logs` still reads
  it. olm's DNS watchdog opens the same file the same way (third_party).
- Companion pipes on Windows: the desktop's manager pipes give Everyone only
  `0x12019b`, so the secrets pipe is dialed with
  `GENERIC_READ|FILE_WRITE_DATA`. The desktop's old pipe names (tried only
  when the current ones don't exist) must also be served by the installed
  `%ProgramFiles%\Drivetek Connect\DrivetekConnect.exe`
  (`winpipe.DialLegacy`). The serving process's image is read without
  opening it, through `NtQuerySystemInformation(SystemProcessIdInformation)`,
  which a standard user may use for a SYSTEM process; the NT path it gives
  (`\Device\HarddiskVolume3\...`) is compared with the expected path's
  drive mapped by `QueryDosDevice`. When that fails it falls back to
  opening the process, and refuses the pipe with an error if that fails
  too.
- Toolchain go1.26.12 and `golang.org/x/net` v0.64.0; `govulncheck ./...`
  with `GOOS` linux, windows and darwin reports nothing reachable.

## Docker, Nix and line endings

- The `Dockerfile` copies `third_party/olm` with `go.mod` and `go.sum`
  before `go mod download`: the `replace` points there, so without it the
  download step fails.
- `flake.nix`'s `vendorHash` covers every module in `go.sum` and the
  vendored `third_party/olm` (its `src` is the whole repository, not
  filtered), so it changes whenever either does. **It is stale since the
  patched olm and the `go.sum` changes of 14 December 2026**: run
  `nix build .#drivetek-connect-cli --impure` once (with
  `NIXPKGS_ALLOW_UNFREE=1`), paste the hash its `got:` line reports into
  `vendorHash`, and build again. `nix-build.yml` also runs when `flake.nix`,
  `flake.lock` or `third_party/olm` change.
- `.gitattributes` checks out `*.sh` with LF endings everywhere: the release
  workflow runs `scripts/*.sh` with bash on Windows runners, where
  `core.autocrlf` would give them CRLF.

## What keeps upstream names

Only what `NAMING.md` allows: `LICENSE` and the attribution line; what the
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
"What keeps upstream names"; regenerate `docs/` with `make docs`.
