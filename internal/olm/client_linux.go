//go:build linux

package olm

// CompanionAgentName is the OLM agent identifier used by the Drivetek Connect
// desktop app on Linux.
// Must match the Agent value in the Linux app's OLM tunnel config.
const CompanionAgentName = "Drivetek Connect Linux"

// desktopAppSocketPath is the socket the Drivetek Connect desktop app's OLM listens
// on. It is distinct from defaultSocketPath, which the CLI's own client uses.
const desktopAppSocketPath = "/run/drivetek-connect-client/olm.sock"
