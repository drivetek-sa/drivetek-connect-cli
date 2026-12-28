## drivetek-connect service install exit-node

Install and start this device's exit node background service

### Synopsis

Install a background service that runs 'drivetek-connect up exit-node', then
start it immediately.

It uses the credentials 'drivetek-connect exit-node offer' saved, or those in
--config-file (a JSON file with "endpoint", "id" and "secret").

```
drivetek-connect service install exit-node [flags]
```

### Options

```
      --config-file string   Path to a file with the exit node's credentials
  -h, --help                 help for exit-node
```

### SEE ALSO

* [drivetek-connect service install](drivetek-connect_service_install.md)	 - Install and start a background service

