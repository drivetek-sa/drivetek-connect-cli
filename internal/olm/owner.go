package olm

import (
	"fmt"
	"os"
	"strings"
)

// APIOwnerEnv names the user the CLI's own tunnel API belongs to: a decimal
// UID on Linux and macOS, a SID on Windows. The process that starts the
// tunnel sets it (the detached `up` for its root child, `service install
// client` in the service's environment), so the tunnel, which runs as
// root or SYSTEM, gives that user its socket or pipe.
const APIOwnerEnv = "DRIVETEK_CONNECT_API_OWNER"

// TunnelAPIOwner returns the owner for the API of the tunnel this process
// runs: APIOwnerEnv when set, otherwise the invoking user (InvokingUserOwner).
// Empty means only root/SYSTEM and administrators may use the API.
//
// olm starts the API restricted to that owner (olm.OlmConfig.RestrictAPI):
// Linux and macOS serve a 0600 socket the owner owns, and check each
// connection's UID; Windows gives the pipe a DACL of SYSTEM, Administrators
// and the owner. Upstream's socket was 0666 and its pipe let Everyone in, so
// any local user could stop the tunnel or point it at another server.
func TunnelAPIOwner() (string, error) {
	if v := strings.TrimSpace(os.Getenv(APIOwnerEnv)); v != "" {
		if err := checkAPIOwner(v); err != nil {
			return "", fmt.Errorf("%s: %w", APIOwnerEnv, err)
		}
		return v, nil
	}
	return InvokingUserOwner()
}
