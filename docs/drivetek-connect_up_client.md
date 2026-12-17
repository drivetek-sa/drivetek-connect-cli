## drivetek-connect up client

Start a client connection

### Synopsis

Bring up a client tunneled connection.

A machine can enroll itself instead of passing --id and --secret: with
--enrollment-key (a machine enrollment key from the organization's
Enrollment Keys page) and --endpoint, the first run makes its machine client
on the server and keeps the credentials in the CLI's config directory; later
runs with the same key reuse them.

On Windows, only machine clients are supported: --id and --secret (or
--enrollment-key) and --endpoint must all be passed explicitly. Interactive login isn't
supported - use the desktop app for that. Without --attach, instead of a
background process this installs the same service 'drivetek-connect service
install client' would, with the settings resolved for this run, tails its
logs, and removes the service again when you press Ctrl+C. --attach only
works under that service: olm creates its tunnel interface only inside a
Windows service.

```
drivetek-connect up client [flags]
```

### Options

```
      --attach                       Run in attached (foreground) mode, (default: detached (background) mode)
      --disable-jit                  Connect to every site when the tunnel comes up instead of one at a time on first use. Use this for batch work across many sites; by default the server connects sites just in time once a client has more sites than the organization's limit (default false)
      --disable-relay                Disable relay connections (default false)
      --endpoint string              Client endpoint (required if not logged in)
      --enrollment-key key           Machine enrollment key: make this machine's client with it on the first run, then reuse it (instead of --id and --secret; needs --endpoint). Also read from DRIVETEK_CONNECT_ENROLLMENT_KEY
      --enrollment-name string       Name of the machine client --enrollment-key makes (default: this host's name)
      --exit-node NICE-ID            Exit node NICE-ID to route all traffic through for this connection, overriding the exit node saved by 'drivetek-connect select exit-node'. Requires being logged in
      --exit-node-resource-id int    ID of the exit node resource the --exit-node-site-ids belong to, so changes to that resource are applied while connected
      --exit-node-site-ids ints      Site IDs to route all traffic through as an exit node (default: the exit node saved by 'drivetek-connect select exit-node', if any). Requires --exit-node-resource-id
      --exit-node-takes-precedence   Do not add routes or resolve aliases for individual resources, so all traffic is sent through the exit node instead of directly to resources (default false)
  -h, --help                         help for client
      --holepunch                    Enable holepunching (default true)
      --http-addr string             HTTP address for API server
      --id string                    Client ID (optional, will use user info if not provided)
      --interface-name name          Interface name (default "drivetek-cli")
      --log-level string             Log level (default "info")
      --match-domains strings        FQDN wildcard patterns (e.g. '*.proxy.internal') to check against local records/upstream DNS; queries for non-matching domains go directly to the system's DNS servers (default: match all domains, or the value from config if set)
      --mtu int                      Maximum transmission unit (default 1280)
      --netstack-dns server          DNS server to use for Netstack. This handles DNS resolution outside of the upstream servers.
      --org string                   Organization ID (default: selected organization if logged in)
      --override-dns                 When enabled, the client uses custom DNS servers to resolve internal resources and aliases. This overrides your system's default DNS settings. Queries that cannot be resolved as a resource will be forwarded to your configured Upstream DNS Server. (default true)
      --ping-interval interval       Ping interval (default 5s)
      --ping-timeout timeout         Ping timeout (default 5s)
      --prefer-local-routes          Add tunnel routes with a high metric so overlapping local/connected routes take precedence (default false)
      --secret string                Client secret (optional, will use user info if not provided)
      --silent                       Disable TUI and run silently when detached
      --subnet-router                Enable this client to act as a subnet router: traffic forwarded from the local network is NATed to this client's own tunnel IP before going out over the tunnel. Linux only, requires CAP_NET_ADMIN. (default false)
      --tls-client-cert path         TLS client certificate path
      --tunnel-dns                   When enabled, DNS queries are routed through the tunnel for remote resolution. To ensure queries are tunneled correctly, you must define the DNS server as a resource and enter its address as an Upstream DNS Server.
      --upstream-dns strings         List of DNS servers to use for external DNS resolution if overriding system DNS
```

### SEE ALSO

* [drivetek-connect up](drivetek-connect_up.md)	 - Start a connection

