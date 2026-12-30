# Patched newt for Drivetek Connect

This folder is `github.com/fosrl/newt` **v1.22.2** (the module as `go mod
download` fetches it, license AGPL-3.0 in `LICENSE`) with one local change. The
CLI uses it through `replace github.com/fosrl/newt => ./third_party/newt` in
`../../go.mod`.

## The change: a site survives a second configuration

`clients/clients.go`, `handleConfig`. A site keeps its direct connections when the
connection to the server drops before the site's tunnel is up, and takes over what
changed in the meantime.

`newt/reconnect_test.go` runs a connector against a server that drops the
connection three times, with real clients that open a page behind it.

## Tests

```sh
cd third_party/newt
go test ./clients ./newt
```
