## drivetek-connect up exit-node

Run this device as an exit node

### Synopsis

Run this device as an exit node: people your administrator allows can send
their internet traffic through it, and websites see this device's address.

They reach the internet only. This device itself, its local network and
anything you reach through Drivetek Connect stay closed to them, whatever the
server asks for.

The credentials come from 'drivetek-connect exit-node offer', or from --id,
--secret and --endpoint. This accepts the same flags as 'drivetek-connect up
site'; those for anything but forwarding have no effect.

```
drivetek-connect up exit-node [flags]
```

### Options

```
  -h, --help   help for exit-node
```

### SEE ALSO

* [drivetek-connect up](drivetek-connect_up.md)	 - Start a connection

