#!/bin/sh

set -e

# Call this as the first thing so that if the user has added custom certificates
# to /usr/local/share/ca-certificates/ they will be used by drivetek-connect.
update-ca-certificates

# Machine client: DRIVETEK_CONNECT_ENDPOINT, CLIENT_ID and CLIENT_SECRET.
if [ -n "$DRIVETEK_CONNECT_ENDPOINT" ] && [ -n "$CLIENT_ID" ] && [ -n "$CLIENT_SECRET" ]; then
    exec drivetek-connect up client --attach --id "$CLIENT_ID" --secret "$CLIENT_SECRET" --endpoint "$DRIVETEK_CONNECT_ENDPOINT" "$@"
fi

# Site (Newt): SITE_ID/SITE_SECRET (and any other newt environment variables)
# are read directly by `up site`. The endpoint is DRIVETEK_CONNECT_ENDPOINT,
# passed on as newt's --endpoint (newt's own variable for it works too).
if [ -n "$SITE_ID" ] && [ -n "$SITE_SECRET" ]; then
    if [ -n "$DRIVETEK_CONNECT_ENDPOINT" ]; then
        exec drivetek-connect up site --endpoint "$DRIVETEK_CONNECT_ENDPOINT" "$@"
    fi
    exec drivetek-connect up site "$@"
fi

# If no arguments provided, run drivetek-connect with default behavior
if [ $# -eq 0 ]; then
    exec drivetek-connect
fi

# If first arg is a flag (starts with -), prepend drivetek-connect
if [ "${1#-}" != "$1" ]; then
    exec drivetek-connect "$@"
fi

# If first arg is a shell or absolute path, execute as-is
case "$1" in
    sh|bash|/*)
        exec "$@"
        ;;
    *)
        # Otherwise, treat as a drivetek-connect subcommand
        exec drivetek-connect "$@"
        ;;
esac
