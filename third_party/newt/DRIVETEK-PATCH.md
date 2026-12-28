# Patched newt for Drivetek Connect

This folder is `github.com/fosrl/newt` **v1.22.2** (the module as `go mod
download` fetches it, license AGPL-3.0 in `LICENSE`) with one local change. The
CLI uses it through `replace github.com/fosrl/newt => ./third_party/newt` in
`../../go.mod`.

## The change: internet-only mode

`newt.Config.InternetOnly` runs the connector as a device's exit node. Upstream
forwards an exit node's `0.0.0.0/0` rule to any address the device can reach:
the device's own services, its local network, and whatever its owner reaches
through a tunnel of their own. On a server that is the point of a site; on
someone's laptop it would hand their home and work network to everyone who uses
the exit node. With the mode on:

- **Where traffic may go** (`netstack2/egress.go`). Only to public addresses
  that are not the device's own and not on a network its interfaces are on. TCP
  is checked before the handshake and again by the dialer on the address it
  connects to, UDP and ping before the first packet. If the device's networks or
  its default route can't be read, nothing passes.
- **How it leaves** (`netstack2/egress_{linux,darwin,windows}.go`). Through the
  interface of the default route, not through a tunnel on the device. On
  Android the VPN service already keeps the app's sockets out.
- **Rules from the server.** A rule that rewrites the destination or has the
  connector answer HTTP is dropped (`AddSubnetRule`, `ReplaceAllSubnetRules`).
- **Everything else a site connector does is off** (`newt/internetonly.go`):
  public resource targets, health checks, SSH, the browser gateway, Docker,
  Kubernetes and blueprints. Handlers are kept from a list
  (`internetOnlyMessages`, `websocket.Client.RetainHandlers`), so a message type
  that a later version adds is off until someone sorts it.
- The `ping` command is not used, since it can't be held to an interface.

`Config.OnRejected` (`websocket/rejected.go`) says when the server has refused the
credentials three times in a row, and ends the tries. Upstream asks every 3
seconds for ever, also after an administrator removed the exit node or blocked the
device.

Without the option nothing changes. `up site` doesn't set it.

Small edits carry a `Drivetek:` comment: `netstack2/{proxy,tun,handlers}.go`,
`clients/clients.go`, `newt/{config,clients,connect,data,newt}.go`,
`websocket/client.go`.

## Tests

```sh
cd third_party/newt
go test ./netstack2 ./newt
go test -c -o /tmp/netstack2.test ./netstack2
NETNS_TEST=1 unshare -Urn /tmp/netstack2.test -test.run TestInternetOnlyNetns -test.v
```

The last one builds a device with a home network, a public network, its owner's
tunnel and a service of its own, and makes real connections through it, first
without the mode (everything answers) and then with it (only the internet does).

## Bumping newt

1. Replace this folder with the new release
   (`cp -r $(go env GOMODCACHE)/github.com/fosrl/newt@vX.Y.Z third_party/newt`,
   then `chmod -R u+w`), re-apply the change, keep this file, update the version
   above and bump the `require` line in `../../go.mod`.
2. `TestInternetOnlyMessagesAreSorted` fails for every message type that is new
   or gone: decide which side it belongs on.
3. Look for new places that open connections (`grep -rn 'Dial\|ListenPacket'
   netstack2 newt clients`) and new `Config` fields, then run the tests above.

## After any change to this folder

`vendorHash` in `../../flake.nix` covers this code too. The `nix-build` check
fails with the hash to put there.
