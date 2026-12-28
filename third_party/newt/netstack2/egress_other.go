//go:build !linux && !darwin && !windows

package netstack2

import "errors"

func physicalInterface() (int, bool, error) {
	return 0, true, errors.New("internet-only mode is not supported on this system")
}

func pinSocket(uintptr, string, int) error { return nil }
