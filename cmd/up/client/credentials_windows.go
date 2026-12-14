package client

import "errors"

// readCredentialsFile is not used on Windows: the client service gets the
// credentials in its environment (runWindowsMachineClient).
func readCredentialsFile(path string) (string, string, error) {
	return "", "", errors.New("a credentials file is not supported on Windows")
}
