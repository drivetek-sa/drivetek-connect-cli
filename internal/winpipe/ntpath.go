package winpipe

import "strings"

// splitDrive splits a Win32 path like C:\Program Files\x into its drive
// ("C:") and the rest ("\Program Files\x").
func splitDrive(win32Path string) (drive, rest string, ok bool) {
	if len(win32Path) < 3 || win32Path[1] != ':' || (win32Path[2] != '\\' && win32Path[2] != '/') {
		return "", "", false
	}
	c := win32Path[0] | 0x20
	if c < 'a' || c > 'z' {
		return "", "", false
	}
	return win32Path[:2], win32Path[2:], true
}

// ntPathMatches reports whether ntPath, an NT path such as
// \Device\HarddiskVolume3\Program Files\x.exe, names win32Path, such as
// C:\Program Files\x.exe, whose drive is the NT device device
// (\Device\HarddiskVolume3). Compared case-insensitively, as Windows does.
func ntPathMatches(ntPath, device, win32Path string) bool {
	_, rest, ok := splitDrive(win32Path)
	if !ok || device == "" {
		return false
	}
	want := strings.TrimRight(device, `\`) + strings.ReplaceAll(rest, "/", `\`)
	return strings.EqualFold(ntPath, want)
}
