//go:build !windows

package olm

import (
	"fmt"
	"os"
	"os/user"
	"strconv"
)

// InvokingUserOwner returns the UID of the user who ran the CLI. Run as root,
// that is the user sudo, pkexec or doas ran it for (SUDO_UID, PKEXEC_UID, or
// DOAS_USER's UID, first set wins), and empty for root itself, whose tunnels
// only root may use. Otherwise it is this process's UID: the variables are
// trusted only from root, as whoever runs the CLI can set them.
func InvokingUserOwner() (string, error) {
	return invokingUserOwner(os.Geteuid(), os.Getuid(), os.Getenv, lookupUserUID)
}

func invokingUserOwner(euid, uid int, getenv func(string) string, lookupUID func(string) (string, error)) (string, error) {
	if euid != 0 {
		return strconv.Itoa(uid), nil
	}
	owner, from := "", ""
	for _, name := range []string{"SUDO_UID", "PKEXEC_UID"} {
		if v := getenv(name); v != "" {
			owner, from = v, name
			break
		}
	}
	if owner == "" {
		if name := getenv("DOAS_USER"); name != "" {
			v, err := lookupUID(name)
			if err != nil {
				return "", fmt.Errorf("DOAS_USER: finding user %q: %w; set %s to their UID", name, err, APIOwnerEnv)
			}
			owner, from = v, "DOAS_USER"
		}
	}
	if owner == "" {
		if uid != 0 {
			return strconv.Itoa(uid), nil
		}
		return "", nil
	}
	if err := checkAPIOwner(owner); err != nil {
		return "", fmt.Errorf("%s: %w", from, err)
	}
	if owner == "0" {
		return "", nil
	}
	return owner, nil
}

func lookupUserUID(name string) (string, error) {
	u, err := user.Lookup(name)
	if err != nil {
		return "", err
	}
	return u.Uid, nil
}

func checkAPIOwner(owner string) error {
	if _, err := strconv.ParseUint(owner, 10, 32); err != nil {
		return fmt.Errorf("not a UID: %q", owner)
	}
	return nil
}
