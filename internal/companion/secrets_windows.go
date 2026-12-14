//go:build windows

package companion

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/t1nk333r/drivetek-connect-cli/internal/winpipe"
	"golang.org/x/sys/windows"
)

// cliSecretsPipePath is the manager service's secrets pipe. It is under
// ProtectedPrefix\Administrators, where only administrators and SYSTEM can
// create a pipe, so another local user can't pose as the manager.
const cliSecretsPipePath = `\\.\pipe\ProtectedPrefix\Administrators\DrivetekConnect\manager-cli-secrets`

// legacyCLISecretsPipePath is the pipe of desktop apps from before the move
// under ProtectedPrefix, tried only when cliSecretsPipePath doesn't exist.
const legacyCLISecretsPipePath = `\\.\pipe\drivetek-connect-manager-cli-secrets`

// pipeSecretsClient asks the Drivetek Connect Manager service for secrets over its
// named pipe.
type pipeSecretsClient struct {
	pipePath       string
	legacyPipePath string
}

func newPipeSecretsClient() SecretsClient {
	return &pipeSecretsClient{pipePath: cliSecretsPipePath, legacyPipePath: legacyCLISecretsPipePath}
}

func (c *pipeSecretsClient) GetUserSecrets(userID string) (UserSecrets, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	// Every pipe, old name or new, must be served by the manager service
	// (SYSTEM) before the request goes out: the answer is the user's
	// session and tunnel credentials. The manager's pipes give Everyone
	// only 0x12019b, without the right to add a pipe instance that
	// GENERIC_WRITE asks for, so the dial asks for read and write data
	// only.
	conn, err := winpipe.DialSystemAccess(ctx, c.pipePath, windows.GENERIC_READ|windows.FILE_WRITE_DATA)
	// An older desktop app only when the current pipe doesn't exist: one
	// that exists but refuses, is busy or isn't served by SYSTEM is not a
	// reason to try a name any user could have created. Its server must
	// also be the installed DrivetekConnect.exe (see winpipe.DialLegacy).
	if err != nil && errors.Is(err, os.ErrNotExist) && c.legacyPipePath != "" {
		legacy, legacyErr := winpipe.DialLegacy(ctx, c.legacyPipePath)
		if legacyErr == nil {
			conn, err = legacy, nil
		} else if !errors.Is(legacyErr, os.ErrNotExist) {
			err = legacyErr
		}
	}
	if err != nil {
		return UserSecrets{}, fmt.Errorf("connect to manager secrets pipe: %w", err)
	}
	defer conn.Close()
	return requestSecrets(conn, userID)
}
