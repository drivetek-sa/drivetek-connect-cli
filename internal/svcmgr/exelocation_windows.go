//go:build windows

package svcmgr

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// errExeLocation explains what to do when checkedExecutable refuses the
// running binary.
var errExeLocation = errors.New("the service runs as SYSTEM, so the drivetek-connect.exe it starts must be one only administrators can change. " +
	"Install the CLI with drivetek-connect_windows_installer.msi (it installs to Program Files) " +
	"and run `drivetek-connect service install ...` from an elevated prompt with that copy")

// checkedExecutable returns this executable's final path (every junction,
// symlink and short name resolved), the path the service must be registered
// with, after checking it is inside Program Files and that only SYSTEM,
// Administrators and TrustedInstaller can change it, its folder's other
// files (wintun.dll, which the client service loads as SYSTEM) and every
// folder up to Program Files (checkAdminOnlyEntry). A copy in Downloads or
// %USERPROFILE%\bin that an administrator installed the service for once
// could later be replaced by the user, and run as SYSTEM.
//
// The same rule as the desktop app's manager service (managers/
// install_windows.go there).
func checkedExecutable() (string, error) {
	path, err := executableFinalPath()
	if err != nil {
		return "", fmt.Errorf("refusing to install the service: %v.\n%w", err, errExeLocation)
	}
	dir := normalizeDir(filepath.Dir(path))
	for _, pf := range programFilesDirs() {
		if !filepath.IsAbs(pf) || !strings.HasPrefix(dir, normalizeDir(pf)) {
			continue
		}
		if err := checkAdminOnlyPath(path, pf); err != nil {
			return "", fmt.Errorf("refusing to install the service: %v.\n%w", err, errExeLocation)
		}
		return path, nil
	}
	return "", fmt.Errorf("refusing to install the service: %s is not inside Program Files.\n%w", path, errExeLocation)
}

// programFilesDirs returns the Program Files folders.
func programFilesDirs() []string {
	var dirs []string
	for _, id := range []*windows.KNOWNFOLDERID{windows.FOLDERID_ProgramFiles, windows.FOLDERID_ProgramFilesX64, windows.FOLDERID_ProgramFilesX86} {
		// FOLDERID_ProgramFilesX64 fails in a 32-bit process; skip it.
		if dir, err := windows.KnownFolderPath(id, windows.KF_FLAG_DEFAULT); err == nil && dir != "" {
			dirs = append(dirs, dir)
		}
	}
	return dirs
}

// normalizeDir cleans an absolute path for a case-insensitive prefix check,
// ending it in a separator so C:\Program Files Evil doesn't match
// C:\Program Files.
func normalizeDir(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		// Also expands 8.3 short names such as PROGRA~1.
		path = resolved
	}
	path = strings.ToLower(filepath.Clean(path))
	if !strings.HasSuffix(path, string(filepath.Separator)) {
		path += string(filepath.Separator)
	}
	return path
}

// fileDeleteChild is FILE_DELETE_CHILD, which x/sys/windows doesn't define.
const fileDeleteChild = 0x40

// trustedInstallerSID is NT SERVICE\TrustedInstaller, which owns Program
// Files.
const trustedInstallerSID = "S-1-5-80-956008885-3418522649-1831038044-1853292631-2271478464"

// userWriteRights are the rights that would let whoever holds them replace
// a file or what a folder holds, or change who may: write or append (in a
// folder, add files or folders), delete, delete what a folder holds, and
// change the permissions or owner.
const userWriteRights = windows.FILE_WRITE_DATA | windows.FILE_APPEND_DATA | fileDeleteChild |
	windows.DELETE | windows.WRITE_DAC | windows.WRITE_OWNER | windows.GENERIC_WRITE | windows.GENERIC_ALL

// ACE types (winnt.h) with an access mask that allows, not denies.
const (
	accessAllowedCompoundACEType       = 0x4
	accessAllowedObjectACEType         = 0x5
	accessAllowedCallbackACEType       = 0x9
	accessAllowedCallbackObjectACEType = 0xB
)

// checkAdminOnlyPath checks exe, every other entry in its folder, and every
// folder above it up to and including the Program Files folder pf with
// checkAdminOnlyEntry. Being under Program Files isn't enough on its own: an
// administrator can create a folder there that users may write to.
func checkAdminOnlyPath(exe, pf string) error {
	root := normalizeDir(pf)
	paths := []string{exe}
	entries, err := os.ReadDir(filepath.Dir(exe))
	if err != nil {
		return fmt.Errorf("%s cannot be listed: %w", filepath.Dir(exe), err)
	}
	for _, e := range entries {
		if p := filepath.Join(filepath.Dir(exe), e.Name()); !strings.EqualFold(p, exe) {
			paths = append(paths, p)
		}
	}
	for dir := filepath.Dir(exe); ; {
		paths = append(paths, dir)
		if normalizeDir(dir) == root {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return fmt.Errorf("%s is not inside %s", exe, pf)
		}
		dir = parent
	}
	for _, p := range paths {
		if err := checkAdminOnlyEntry(p); err != nil {
			return err
		}
	}
	return nil
}

// checkAdminOnlyEntry fails unless path (opened as itself, not what it may
// point to) is owned by SYSTEM, Administrators or TrustedInstaller, and no
// one else is allowed to change it.
func checkAdminOnlyEntry(path string) error {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	h, err := windows.CreateFile(p, windows.READ_CONTROL|windows.FILE_READ_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return fmt.Errorf("%s cannot be checked: %w", path, err)
	}
	defer windows.CloseHandle(h)
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &info); err != nil {
		return fmt.Errorf("%s cannot be checked: %w", path, err)
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return fmt.Errorf("%s is a reparse point", path)
	}
	sd, err := windows.GetSecurityInfo(h, windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return fmt.Errorf("%s: reading its permissions: %w", path, err)
	}
	owner, _, err := sd.Owner()
	if err != nil || owner == nil {
		return fmt.Errorf("%s has no owner", path)
	}
	if !owner.IsWellKnown(windows.WinLocalSystemSid) && !owner.IsWellKnown(windows.WinBuiltinAdministratorsSid) &&
		owner.String() != trustedInstallerSID {
		return fmt.Errorf("%s is owned by %s, not SYSTEM, Administrators or TrustedInstaller", path, owner.String())
	}
	dacl, _, err := sd.DACL()
	if err != nil || dacl == nil {
		// No DACL gives everyone full access.
		return fmt.Errorf("%s has no permissions set, so anyone may change it", path)
	}
	for i := uint32(0); i < uint32(dacl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, i, &ace); err != nil {
			return fmt.Errorf("%s: reading its permissions: %w", path, err)
		}
		// An inherit-only entry is only passed on to what is created inside.
		if ace.Header.AceFlags&windows.INHERIT_ONLY_ACE != 0 || ace.Mask&userWriteRights == 0 {
			continue
		}
		switch ace.Header.AceType {
		case windows.ACCESS_ALLOWED_ACE_TYPE, accessAllowedCallbackACEType:
			// Same layout: the SID follows the mask.
			sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
			if !adminOnlyWriter(sid) {
				return fmt.Errorf("%s lets %s change it", path, sid.String())
			}
		case accessAllowedCompoundACEType, accessAllowedObjectACEType, accessAllowedCallbackObjectACEType:
			// Not expected on a file; whom it allows isn't read here.
			return fmt.Errorf("%s has an unusual permission entry (type %d) that allows changing it", path, ace.Header.AceType)
		}
		// Deny entries take nothing away from this check.
	}
	return nil
}

// adminOnlyWriter reports whether sid may hold the right to change the
// program's files: SYSTEM, Administrators, TrustedInstaller, or OWNER
// RIGHTS (the owner, already checked to be one of those).
func adminOnlyWriter(sid *windows.SID) bool {
	return sid.IsWellKnown(windows.WinLocalSystemSid) || sid.IsWellKnown(windows.WinBuiltinAdministratorsSid) ||
		sid.IsWellKnown(windows.WinCreatorOwnerRightsSid) || sid.String() == trustedInstallerSID
}

// executableFinalPath returns where this executable really is: os.Executable
// opened, and its path read back from the handle (GetFinalPathNameByHandle),
// which resolves every junction, symlink and short name in it. A path on a
// network share is refused.
func executableFinalPath() (string, error) {
	path, err := os.Executable()
	if err != nil {
		return "", err
	}
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", err
	}
	h, err := windows.CreateFile(p, windows.FILE_READ_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return "", fmt.Errorf("open %s: %w", path, err)
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, windows.MAX_PATH)
	for {
		// Flags 0: FILE_NAME_NORMALIZED, VOLUME_NAME_DOS.
		n, err := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), 0)
		if err != nil {
			return "", fmt.Errorf("resolving %s: %w", path, err)
		}
		if int(n) < len(buf) {
			buf = buf[:n]
			break
		}
		if n > 32768 {
			return "", fmt.Errorf("resolving %s: path too long", path)
		}
		buf = make([]uint16, n+1)
	}
	final := windows.UTF16ToString(buf)
	switch {
	case strings.HasPrefix(final, `\\?\UNC\`):
		return "", fmt.Errorf("%s is on the network share %s", path, final)
	case strings.HasPrefix(final, `\\?\`):
		final = final[len(`\\?\`):]
	}
	return final, nil
}
