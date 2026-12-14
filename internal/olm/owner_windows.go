//go:build windows

package olm

import (
	"fmt"

	"golang.org/x/sys/windows"
)

// InvokingUserOwner returns the SID of the user this process runs as (an
// elevated administrator's own SID, not Administrators). Empty for SYSTEM,
// whose tunnels only SYSTEM and administrators may use.
func InvokingUserOwner() (string, error) {
	tu, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", fmt.Errorf("finding the current user: %w", err)
	}
	if tu.User.Sid.IsWellKnown(windows.WinLocalSystemSid) {
		return "", nil
	}
	return tu.User.Sid.String(), nil
}

func checkAPIOwner(owner string) error {
	if _, err := windows.StringToSid(owner); err != nil {
		return fmt.Errorf("not a SID: %q", owner)
	}
	return nil
}
