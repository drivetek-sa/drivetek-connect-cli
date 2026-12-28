## drivetek-connect service

Manage background services that keep a site, client or exit node running persistently

### Synopsis

Install, remove, and monitor background services that run 'drivetek-connect up site',
'drivetek-connect up client' or 'drivetek-connect up exit-node' persistently,
restarting them automatically if they crash or the machine reboots.

Backed by systemd on Linux, launchd on macOS, and a Windows Service on
Windows. Must be run as root (Linux/macOS) or from an elevated prompt
(Windows). The client (machine client) service isn't available on Windows
yet, since 'drivetek-connect up client' itself doesn't support Windows.

### Options

```
  -h, --help   help for service
```

### SEE ALSO

* [drivetek-connect](drivetek-connect.md)	 - Drivetek Connect CLI
* [drivetek-connect service install](drivetek-connect_service_install.md)	 - Install and start a background service
* [drivetek-connect service logs](drivetek-connect_service_logs.md)	 - Follow a background service's logs
* [drivetek-connect service status](drivetek-connect_service_status.md)	 - Show a background service's status
* [drivetek-connect service uninstall](drivetek-connect_service_uninstall.md)	 - Stop and remove a background service

