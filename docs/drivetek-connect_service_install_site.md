## drivetek-connect service install site

Install and start the site connector background service

### Synopsis

Install a background service for this site, then start it immediately.

Credentials can be given directly (--id, --secret, --endpoint) or via a
newt config file (--config-file), in which case the flags are optional and
any that are set override the file's values.

```
drivetek-connect service install site [flags]
```

### Options

```
      --config-file string   Path to a newt config file passed through to 'drivetek-connect up site'
      --disable-clients      Disable accepting client connections
      --disable-ssh          Disable SSH to this site through the server
      --endpoint string      Server endpoint, e.g. https://connect.aloqaili.xyz (required unless --config-file is set)
  -h, --help                 help for site
      --id string            Site ID (required unless --config-file is set)
      --secret string        Site secret (required unless --config-file is set)
```

### SEE ALSO

* [drivetek-connect service install](drivetek-connect_service_install.md)	 - Install and start a background service

