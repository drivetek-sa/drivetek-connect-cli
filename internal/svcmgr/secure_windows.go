//go:build windows

package svcmgr

// The services run as SYSTEM and write their logs to
// %ProgramData%\drivetek-connect-cli\logs. %ProgramData% lets every user
// create folders, which inherit that, so a user could create the folder
// first (or the logs folder in one an earlier version created with
// os.MkdirAll) and make logs a junction: SYSTEM would then create and append
// to <service>.log wherever it points, and uninstall would delete there.
// prepareLogDir creates both folders with a protected DACL and sets aside
// anything there SYSTEM or Administrators don't own or that is a reparse
// point; log files are opened by handle without following a reparse point.
// The pattern is the desktop fork's config/secure_windows.go.
//
// The service registry key holds the credentials in its Environment value,
// which the default key DACL lets Users read; protectServiceKey closes it.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	// SYSTEM and Administrators: full control. Users: read, so `service
	// logs` works for anyone who could read them before. The OWNER RIGHTS
	// entry (OW) leaves an owner only what the other entries give them, so
	// owning something never brings WRITE_DAC.
	dataDirSDDL = "D:PAI(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;0x1200a9;;;BU)(A;OICI;RC;;;OW)"
	// logFileSDDL is what a file in logs inherits from dataDirSDDL.
	logFileSDDL = "D:PAI(A;;FA;;;SY)(A;;FA;;;BA)(A;;0x1200a9;;;BU)(A;;RC;;;OW)"

	// serviceKeySDDL is the service registry key's DACL: SYSTEM and
	// Administrators only (CI: its subkeys inherit it). Users could read
	// the Environment value, and with it the client and site secrets.
	serviceKeySDDL = "D:P(A;CI;KA;;;SY)(A;CI;KA;;;BA)"

	// untrustedMarker is in the name of everything set aside.
	untrustedMarker = ".untrusted-"
)

// setAsideRetryDelays are the pauses between tries to move an untrusted
// entry aside, about 5 s in all: a process that is closing can hold it.
var setAsideRetryDelays = []time.Duration{
	250 * time.Millisecond, 500 * time.Millisecond, time.Second, 1250 * time.Millisecond, 2 * time.Second,
}

// dataDir is %ProgramData%\drivetek-connect-cli, from the known-folder API
// (the environment only when that fails).
func dataDir() string {
	pd, err := windows.KnownFolderPath(windows.FOLDERID_ProgramData, windows.KF_FLAG_DEFAULT)
	if err != nil || pd == "" {
		pd = os.Getenv("PROGRAMDATA")
	}
	return filepath.Join(pd, "drivetek-connect-cli")
}

// prepareLogDir makes sure the data folder and its logs folder are folders
// SYSTEM or Administrators own, not reparse points, with their DACLs,
// creating them if needed, and sets aside any file in logs SYSTEM or
// Administrators don't own, or that is a reparse point or a hard link. It
// needs SYSTEM or an elevated administrator, and fails closed: on an error,
// nothing may be written there.
func prepareLogDir() error {
	root, logs := dataDir(), logDir()
	for _, dir := range []string{root, logs} {
		if err := ensureTrustedDir(dir); err != nil {
			return err
		}
		// A folder an earlier version created inherited %ProgramData%'s
		// permissions, which let users add entries.
		if err := setDACL(dir, dataDirSDDL); err != nil {
			return fmt.Errorf("restrict %s: %w", dir, err)
		}
	}
	if err := secureFilesIn(logs); err != nil {
		return err
	}
	return logDirTrusted()
}

// logDirTrusted returns an error unless the data and logs folders are
// trusted (requireTrustedDir), so a path in logs leads nowhere else.
func logDirTrusted() error {
	if err := requireTrustedDir(dataDir()); err != nil {
		return err
	}
	return requireTrustedDir(logDir())
}

// openLogFile opens a service log in logs for appending, once both folders
// are trusted (see OpenLogFileNoFollow).
func openLogFile(path string) (*os.File, error) {
	if err := logDirTrusted(); err != nil {
		return nil, err
	}
	return OpenLogFileNoFollow(path)
}

// OpenLogFileNoFollow opens path for appending, creating it if needed, by
// handle without following a reparse point, and refuses a reparse point, a
// folder or a file with more than one name (a hard link). For a SYSTEM
// process writing a log in a folder users may reach.
func OpenLogFileNoFollow(path string) (*os.File, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(p, windows.FILE_APPEND_DATA|windows.FILE_READ_ATTRIBUTES|windows.SYNCHRONIZE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_ALWAYS, windows.FILE_ATTRIBUTE_NORMAL|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &info); err != nil {
		windows.CloseHandle(h)
		return nil, &os.PathError{Op: "check", Path: path, Err: err}
	}
	switch {
	case info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0:
		windows.CloseHandle(h)
		return nil, fmt.Errorf("log file %s is a reparse point", path)
	case info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0:
		windows.CloseHandle(h)
		return nil, fmt.Errorf("log file %s is a folder", path)
	case info.NumberOfLinks > 1:
		windows.CloseHandle(h)
		return nil, fmt.Errorf("log file %s is a hard link to another file", path)
	}
	return os.NewFile(uintptr(h), path), nil
}

// removeLogFile deletes a log in logs, only when both folders are trusted,
// so the path can't lead through a junction. DeleteFile removes a link
// itself, not what it points to.
func removeLogFile(path string) error {
	if err := logDirTrusted(); err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// protectServiceKey gives HKLM\SYSTEM\CurrentControlSet\Services\<name>
// serviceKeySDDL, protected from the Services key's DACL. Install runs it
// before the credentials go into the key's Environment value, and the
// service host at every start, for services an earlier version installed.
func protectServiceKey(name string) error {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Services\`+name,
		windows.READ_CONTROL|windows.WRITE_DAC)
	if err != nil {
		return err
	}
	defer key.Close()
	sd, err := windows.SecurityDescriptorFromString(serviceKeySDDL)
	if err != nil {
		return err
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	return windows.SetSecurityInfo(windows.Handle(key), windows.SE_REGISTRY_KEY,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil)
}

// ensureTrustedDir makes sure path is a folder owned by SYSTEM or
// Administrators and not a reparse point, setting aside anything else there
// first and creating it (with dataDirSDDL) if needed. Someone could create
// it between the two, so it checks again after, and gives up after a few
// tries.
func ensureTrustedDir(path string) error {
	for range 3 {
		if err := setAsideUntrusted(path); err != nil {
			return err
		}
		if err := mkdirWithDACL(path, dataDirSDDL); err != nil && !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
			return fmt.Errorf("create %s: %w", path, err)
		}
		if requireTrustedDir(path) == nil {
			return nil
		}
	}
	return requireTrustedDir(path)
}

// mkdirWithDACL creates the folder path with the DACL sddl from the start,
// so it never has the permissions it would inherit from %ProgramData%.
func mkdirWithDACL(path, sddl string) error {
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return err
	}
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	sa := &windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: sd}
	return windows.CreateDirectory(p, sa)
}

// requireTrustedDir returns an error unless path is a folder owned by SYSTEM
// or Administrators and not a reparse point.
func requireTrustedDir(path string) error {
	h, err := openNoFollow(path, windows.READ_CONTROL|windows.FILE_READ_ATTRIBUTES)
	if err != nil {
		return fmt.Errorf("%s cannot be checked: %w", path, err)
	}
	defer windows.CloseHandle(h)
	st, err := handleState(h)
	switch {
	case err != nil:
		return fmt.Errorf("%s cannot be checked: %w", path, err)
	case st.reparse:
		return fmt.Errorf("%s is a reparse point", path)
	case !st.dir:
		return fmt.Errorf("%s is not a folder", path)
	case !st.ownerTrusted:
		return fmt.Errorf("%s is not owned by SYSTEM or Administrators", path)
	}
	return nil
}

// secureFilesIn gives each file directly in dir logFileSDDL, through its
// handle, and sets aside everything else: what SYSTEM or Administrators
// don't own, reparse points, hard links and folders. Set-aside entries are
// skipped.
func secureFilesIn(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var errs []error
	for _, e := range entries {
		if strings.Contains(e.Name(), untrustedMarker) {
			continue
		}
		path := filepath.Join(dir, e.Name())
		if why := secureFile(path); why != "" {
			if err := setAside(path, why); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}

// secureFile sets path's DACL to logFileSDDL when it is a regular file with
// one name owned by SYSTEM or Administrators. Otherwise, or when that
// fails, it returns why.
func secureFile(path string) (why string) {
	h, err := openNoFollow(path, windows.READ_CONTROL|windows.WRITE_DAC|windows.FILE_READ_ATTRIBUTES)
	if err != nil {
		return "cannot be opened: " + err.Error()
	}
	defer windows.CloseHandle(h)
	st, err := handleState(h)
	switch {
	case err != nil:
		return "cannot be checked: " + err.Error()
	case st.reparse:
		return "is a reparse point"
	case st.dir:
		return "is a folder"
	case st.links > 1:
		return "is a hard link to another file"
	case !st.ownerTrusted:
		return "is not owned by SYSTEM or Administrators"
	}
	if err := setHandleDACL(h, logFileSDDL); err != nil {
		return "cannot be restricted: " + err.Error()
	}
	return ""
}

// setAsideUntrusted renames path out of the way when it exists but SYSTEM or
// Administrators do not own it, or it is a reparse point or a hard link.
// Renaming, unlike deleting, never follows anything its owner put inside it.
func setAsideUntrusted(path string) error {
	h, err := openNoFollow(path, windows.READ_CONTROL|windows.FILE_READ_ATTRIBUTES)
	if err != nil {
		if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) || errors.Is(err, windows.ERROR_PATH_NOT_FOUND) {
			return nil
		}
		return setAside(path, "cannot be checked: "+err.Error())
	}
	st, err := handleState(h)
	windows.CloseHandle(h)
	switch {
	case err != nil:
		return setAside(path, "cannot be checked: "+err.Error())
	case st.reparse:
		return setAside(path, "is a reparse point")
	case !st.dir && st.links > 1:
		return setAside(path, "is a hard link to another file")
	case !st.ownerTrusted:
		return setAside(path, "is not owned by SYSTEM or Administrators")
	}
	return nil
}

// setAside renames path to <path>.untrusted-<time>, trying again for about
// 5 s, and returns an error saying why when it can't.
func setAside(path, why string) error {
	var err error
	for i := 0; ; i++ {
		err = os.Rename(path, fmt.Sprintf("%s%s%d", path, untrustedMarker, time.Now().UnixNano()))
		if err == nil || i == len(setAsideRetryDelays) {
			break
		}
		time.Sleep(setAsideRetryDelays[i])
	}
	if err != nil {
		return fmt.Errorf("%s %s, and moving it aside failed: %w", path, why, err)
	}
	return nil
}

// openNoFollow opens path itself, not what it links to. Folders open too.
func openNoFollow(path string, access uint32) (windows.Handle, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return windows.InvalidHandle, err
	}
	return windows.CreateFile(p, access,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
}

type fileState struct {
	reparse, dir, ownerTrusted bool
	links                      uint32
}

// handleState reads what the checks above need from an open handle.
func handleState(h windows.Handle) (fileState, error) {
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &info); err != nil {
		return fileState{}, err
	}
	st := fileState{
		reparse: info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0,
		dir:     info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0,
		links:   info.NumberOfLinks,
	}
	sd, err := windows.GetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return st, fmt.Errorf("reading the owner: %w", err)
	}
	owner, _, err := sd.Owner()
	if err != nil || owner == nil {
		return st, errors.New("it has no owner")
	}
	st.ownerTrusted = owner.IsWellKnown(windows.WinLocalSystemSid) || owner.IsWellKnown(windows.WinBuiltinAdministratorsSid)
	return st, nil
}

// setDACL sets the DACL of the folder or file path names (a reparse point is
// refused), protected from its parent's, through a handle: unlike
// SetNamedSecurityInfo it doesn't pass entries on to what the folder holds,
// which would follow links in it.
func setDACL(path, sddl string) error {
	h, err := openNoFollow(path, windows.READ_CONTROL|windows.WRITE_DAC|windows.FILE_READ_ATTRIBUTES)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	st, err := handleState(h)
	if err != nil {
		return err
	}
	if st.reparse {
		return fmt.Errorf("%s is a reparse point", path)
	}
	return setHandleDACL(h, sddl)
}

// setHandleDACL sets the DACL of an open file or folder, protected from its
// parent's.
func setHandleDACL(h windows.Handle, sddl string) error {
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return err
	}
	return windows.SetKernelObjectSecurity(h,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, sd)
}
