## drivetek-connect ssh

Run an interactive SSH session

### Synopsis

Run an SSH client in the terminal. Generates a key pair and signs it just-in-time, then connects to the target resource.

By default the system OpenSSH client is used on every platform. You can pass the same options as ssh(1) after the resource name (for example port forwards: -L, -R, -D, and -N), then an optional remote command. Example: drivetek-connect ssh <resource> -L 8080:127.0.0.1:80 -N

Set DRIVETEK_CONNECT_SSH_BINARY to the full path of ssh(1) to override PATH lookup on all platforms.

```
drivetek-connect ssh <resource alias or identifier | username@resource> [flags]
```

### Options

```
      --builtin    Use the built-in SSH client instead of the system OpenSSH binary (interactive shell only)
  -h, --help       help for ssh
  -p, --port int   Remote SSH port (default: 22)
```

### SEE ALSO

* [drivetek-connect](drivetek-connect.md)	 - Drivetek Connect CLI
* [drivetek-connect ssh sign](drivetek-connect_ssh_sign.md)	 - Generate and sign an SSH key, then save to files for use with system SSH.

