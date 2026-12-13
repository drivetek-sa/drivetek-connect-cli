## drivetek-connect service install client

Install and start the client background service

### Synopsis

Install a background service for this machine client, then start it
immediately.

Intended for machine clients (--id/--secret), which don't have an
interactively logged-in user to restart them. The service runs
'drivetek-connect up client --attach' on every platform (on Windows inside the
service process itself).

```
drivetek-connect service install client [flags]
```

### Options

```
      --endpoint string   Server endpoint, e.g. https://p.aloqaili.xyz
  -h, --help              help for client
      --id string         Client ID
      --org string        Organization ID
      --secret string     Client secret
```

### SEE ALSO

* [drivetek-connect service install](drivetek-connect_service_install.md)	 - Install and start a background service

