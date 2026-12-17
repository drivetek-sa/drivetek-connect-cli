# Drivetek Connect CLI

`drivetek-connect` is the command-line client for Drivetek Connect, Drivetek's
self-hosted remote access server at `p.aloqaili.xyz`. It connects a machine as
a client (`drivetek-connect up`), runs a site connector (`drivetek-connect up
site`), opens SSH and SCP sessions to resources (`drivetek-connect ssh`), and
can sign in with a running Drivetek Connect desktop or Mac app (companion
mode).

Based on Pangolin by Fossorial, Inc., AGPL-3.0 ([fosrl/cli](https://github.com/fosrl/cli)).

## Install

Linux and macOS:

```bash
curl -fsSL https://raw.githubusercontent.com/drivetek-sa/drivetek-connect-cli/drivetek/get-cli.sh | sh
```

Windows: run `drivetek-connect_windows_installer.msi` from the
[releases](https://github.com/drivetek-sa/drivetek-connect-cli/releases).

Every download is checked against the release's `SHA256SUMS`.
`drivetek-connect update` updates an installed copy from the same releases.

## Use

```bash
drivetek-connect login            # sign in to https://p.aloqaili.xyz (or a server of your choice)
drivetek-connect up               # connect this machine
drivetek-connect ssh my-server.internal
drivetek-connect --help
```

Every command is documented in [docs/](docs/drivetek-connect.md). What this
fork changes from upstream, how it updates and how it is released is in
[DRIVETEK.md](DRIVETEK.md).

## License

AGPL-3.0; see [LICENSE](LICENSE).
