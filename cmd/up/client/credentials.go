package client

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/t1nk333r/drivetek-connect-cli/internal/companion"
	"github.com/t1nk333r/drivetek-connect-cli/internal/config"
)

// How `drivetek-connect up` hands the OLM credentials to the root process it
// starts with sudo, without putting the secret on that process's command line
// (readable by every local user in /proc for the tunnel's lifetime) or in the
// command sudo logs:
//
//   - credentials from the account store: the child reads them from the
//     store itself (subprocessEnvFromKeyring), and checks they are still the
//     ones the parent chose (subprocessEnvOlmID, not a secret);
//   - --id/--secret given by the user: the parent writes them to a 0600 file
//     (subprocessEnvCredentialsFile), which the child reads and deletes.
const (
	subprocessEnv                = "DRIVETEK_CONNECT_SUBPROCESS"
	subprocessEnvFromKeyring     = "DRIVETEK_CONNECT_CREDENTIALS_FROM_KEYRING"
	subprocessEnvOlmID           = "DRIVETEK_CONNECT_OLM_ID"
	subprocessEnvCredentialsFile = "DRIVETEK_CONNECT_CREDENTIALS_FILE"

	// credentialsFilePrefix starts the name of every credentials file; the
	// child reads no other file.
	credentialsFilePrefix = "drivetek-connect-up-"
	maxCredentialsFile    = 4096
)

type handoffCredentials struct {
	ID     string `json:"id"`
	Secret string `json:"secret"`
}

// writeCredentialsFile writes id and secret to a new file only this user can
// read, and returns its path.
func writeCredentialsFile(id, secret string) (string, error) {
	data, err := json.Marshal(handoffCredentials{ID: id, Secret: secret})
	if err != nil {
		return "", err
	}
	f, err := os.CreateTemp("", credentialsFilePrefix+"*")
	if err != nil {
		return "", fmt.Errorf("failed to create the credentials file: %w", err)
	}
	path := f.Name()
	if err := f.Chmod(0o600); err != nil {
		f.Close()
		os.Remove(path)
		return "", fmt.Errorf("failed to protect the credentials file: %w", err)
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(path)
		return "", fmt.Errorf("failed to write the credentials file: %w", err)
	}
	if err := f.Close(); err != nil {
		os.Remove(path)
		return "", fmt.Errorf("failed to write the credentials file: %w", err)
	}
	return path, nil
}

func parseCredentials(data []byte) (string, string, error) {
	var c handoffCredentials
	if err := json.Unmarshal(data, &c); err != nil {
		return "", "", errors.New("the credentials file is not valid")
	}
	if c.ID == "" || c.Secret == "" {
		return "", "", errors.New("the credentials file has no ID or secret")
	}
	return c.ID, c.Secret, nil
}

// subprocessCredentials returns the OLM ID and secret the parent handed this
// root child, or empty strings when it handed none. endpoint is the server
// the tunnel will connect to.
func subprocessCredentials(accountStore *config.AccountStore, endpoint string) (string, string, error) {
	if path := os.Getenv(subprocessEnvCredentialsFile); path != "" {
		// Not passed on to anything this process starts.
		_ = os.Unsetenv(subprocessEnvCredentialsFile)
		return readCredentialsFile(path)
	}
	if os.Getenv(subprocessEnvFromKeyring) != "1" {
		return "", "", nil
	}
	expectedID := os.Getenv(subprocessEnvOlmID)
	if expectedID == "" {
		return "", "", errors.New("no device credentials were handed over; run the command again")
	}
	if accountStore == nil {
		return "", "", errors.New("could not read the account's device credentials")
	}
	account, err := accountStore.ActiveAccount()
	if err != nil {
		return "", "", fmt.Errorf("could not read the account's device credentials: %w", err)
	}
	creds := account.OlmCredentials
	if creds == nil || creds.ID == "" || creds.Secret == "" {
		return "", "", errors.New("the account has no device credentials; run the command again")
	}
	if creds.ID != expectedID {
		return "", "", errors.New("the active account changed while the client was starting; run the command again")
	}
	if !companion.OlmHostMatches(account.Host, endpoint) {
		return "", "", fmt.Errorf("the account's device credentials are for %s, not %s", account.Host, endpoint)
	}
	return creds.ID, creds.Secret, nil
}

// shellQuote quotes s for sh as one word, with nothing expanded inside it.
// Go's %q leaves $ and ` active inside its double quotes, so a value a server
// chose (an ID, a match domain) could run commands in the root shell.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
