//go:build windows

package winpipe

import (
	"context"
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"strings"
	"unsafe"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

// DialSystem connects to the named pipe path and returns the connection only
// if the process serving it runs as SYSTEM (see CheckServer). Use it for
// pipes under ProtectedPrefix\Administrators, where only SYSTEM and
// administrators can create a pipe; a pipe name alone doesn't prove who
// created it. Older names any user could create go through DialLegacy.
func DialSystem(ctx context.Context, path string) (net.Conn, error) {
	return DialSystemAccess(ctx, path, windows.GENERIC_READ|windows.GENERIC_WRITE)
}

// DialSystemAccess is DialSystem with the given access. The desktop app's
// manager pipes give Everyone only 0x12019b (no FILE_APPEND_DATA, the right
// to add a pipe instance), so their clients dial with
// windows.GENERIC_READ|windows.FILE_WRITE_DATA. The access must include
// READ_CONTROL (GENERIC_READ does) for CheckServer.
func DialSystemAccess(ctx context.Context, path string, access uint32) (net.Conn, error) {
	conn, err := winio.DialPipeAccess(ctx, path, access)
	if err != nil {
		return nil, err
	}
	if err := CheckServer(conn); err != nil {
		conn.Close()
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return conn, nil
}

// DialLegacy connects to one of the desktop app's pipe names from before
// they moved under ProtectedPrefix. Any user can create a pipe with those
// names, and CheckServer goes by the process ID the pipe reports, which a
// pipe whose creator exited (leaving the handle with a child) can share
// with an unrelated SYSTEM process that later got the same ID. So besides
// CheckServer, the serving process must be the installed desktop app,
// DesktopAppImage (checkServerImage). When its image can't be read, the
// pipe is refused.
func DialLegacy(ctx context.Context, path string) (net.Conn, error) {
	conn, err := winio.DialPipeContext(ctx, path)
	if err != nil {
		return nil, err
	}
	if err := CheckServer(conn); err != nil {
		conn.Close()
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if err := checkServerImage(conn); err != nil {
		conn.Close()
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return conn, nil
}

// DesktopAppImage is the desktop app's installed executable,
// %ProgramFiles%\Drivetek Connect\DrivetekConnect.exe, from the known-folder
// API rather than the environment.
func DesktopAppImage() (string, error) {
	pf, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, windows.KF_FLAG_DEFAULT)
	if err != nil {
		return "", fmt.Errorf("finding Program Files: %w", err)
	}
	return filepath.Join(pf, "Drivetek Connect", "DrivetekConnect.exe"), nil
}

// checkServerImage returns an error unless the process serving conn runs
// DesktopAppImage (compared case-insensitively).
//
// The image is read without opening the process
// (NtQuerySystemInformation, SystemProcessIdInformation), which a standard
// user may do for any process: opening the SYSTEM service's process, even
// with PROCESS_QUERY_LIMITED_INFORMATION, is usually refused to them. That
// gives an NT path (\Device\HarddiskVolume3\Program Files\...), compared
// with DesktopAppImage's drive mapped to its device (QueryDosDevice). When
// that fails, the Win32 path from the process is tried; when both fail, the
// pipe is refused.
func checkServerImage(conn net.Conn) error {
	fd, ok := conn.(interface{ Fd() uintptr })
	if !ok {
		return errors.New("can't check who serves the pipe")
	}
	var pid uint32
	if err := windows.GetNamedPipeServerProcessId(windows.Handle(fd.Fd()), &pid); err != nil {
		return fmt.Errorf("finding the pipe's server process: %w", err)
	}
	want, err := DesktopAppImage()
	if err != nil {
		return err
	}

	ntImage, ntErr := processImageNT(pid)
	if ntErr == nil {
		device, devErr := driveDevice(want)
		if devErr == nil {
			if !ntPathMatches(ntImage, device, want) {
				return fmt.Errorf("%w: process %d runs %s, not %s", ErrUntrustedServer, pid, ntImage, want)
			}
			return nil
		}
		ntErr = devErr
	}

	image, err := processImage(pid)
	if err != nil {
		return fmt.Errorf("%w: can't read the image of process %d (%v; %v); "+
			"update the Drivetek Connect desktop app, whose current pipes don't need this check", ErrUntrustedServer, pid, ntErr, err)
	}
	if !strings.EqualFold(filepath.Clean(image), filepath.Clean(want)) {
		return fmt.Errorf("%w: process %d runs %s, not %s", ErrUntrustedServer, pid, image, want)
	}
	return nil
}

// systemProcessIDInformation is SYSTEM_PROCESS_ID_INFORMATION.
type systemProcessIDInformation struct {
	ProcessID uintptr // HANDLE
	ImageName windows.NTUnicodeString
}

// systemProcessIDInformationClass is SystemProcessIdInformation.
const systemProcessIDInformationClass = 88

// processImageNT returns the NT path of the executable process pid runs,
// without opening the process.
func processImageNT(pid uint32) (string, error) {
	// A UNICODE_STRING holds at most 65534 bytes.
	buf := make([]uint16, 32767)
	info := systemProcessIDInformation{
		ProcessID: uintptr(pid),
		ImageName: windows.NTUnicodeString{
			MaximumLength: uint16(len(buf) * 2),
			Buffer:        &buf[0],
		},
	}
	if err := windows.NtQuerySystemInformation(systemProcessIDInformationClass,
		unsafe.Pointer(&info), uint32(unsafe.Sizeof(info)), nil); err != nil {
		return "", fmt.Errorf("NtQuerySystemInformation: %w", err)
	}
	n := int(info.ImageName.Length / 2)
	if n == 0 || n > len(buf) {
		return "", errors.New("NtQuerySystemInformation: no image name")
	}
	return windows.UTF16ToString(buf[:n]), nil
}

// driveDevice returns the NT device of win32Path's drive letter, such as
// \Device\HarddiskVolume3 for C:.
func driveDevice(win32Path string) (string, error) {
	drive, _, ok := splitDrive(win32Path)
	if !ok {
		return "", fmt.Errorf("%s has no drive letter", win32Path)
	}
	name, err := windows.UTF16PtrFromString(drive)
	if err != nil {
		return "", err
	}
	buf := make([]uint16, windows.MAX_PATH)
	n, err := windows.QueryDosDevice(name, &buf[0], uint32(len(buf)))
	if err != nil {
		return "", fmt.Errorf("QueryDosDevice(%s): %w", drive, err)
	}
	// A list of NUL-terminated names; the first is the current mapping.
	device := windows.UTF16ToString(buf[:n])
	if device == "" {
		return "", fmt.Errorf("QueryDosDevice(%s): no device", drive)
	}
	return device, nil
}

// processImage returns the full Win32 path of the executable process pid
// runs. A standard user usually can't open a SYSTEM process even for this.
func processImage(pid uint32) (string, error) {
	p, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(p)
	buf := make([]uint16, windows.MAX_LONG_PATH)
	n := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(p, 0, &buf[0], &n); err != nil {
		return "", err
	}
	return windows.UTF16ToString(buf[:n]), nil
}

// ErrUntrustedServer is wrapped by CheckServer's errors when the pipe is
// served by a process that isn't the desktop app's SYSTEM service.
var ErrUntrustedServer = errors.New("pipe is not served by SYSTEM")

// CheckServer returns an error unless the process serving conn runs as
// SYSTEM. When this user can't read that process's token (a standard user
// can't read a SYSTEM process's token, nor another user's), it accepts the
// pipe only if SYSTEM or Administrators owns it: whoever creates a pipe owns
// it, and only SYSTEM or an elevated administrator can give it either owner.
// The dial must have asked for READ_CONTROL (GENERIC_READ includes it).
func CheckServer(conn net.Conn) error {
	fd, ok := conn.(interface{ Fd() uintptr })
	if !ok {
		return errors.New("can't check who serves the pipe")
	}
	h := windows.Handle(fd.Fd())
	var pid uint32
	if err := windows.GetNamedPipeServerProcessId(h, &pid); err != nil {
		return fmt.Errorf("finding the pipe's server process: %w", err)
	}
	user, err := processUser(pid)
	if err == nil {
		if !user.IsWellKnown(windows.WinLocalSystemSid) {
			return fmt.Errorf("%w: process %d runs as %s", ErrUntrustedServer, pid, user.String())
		}
		return nil
	}
	if !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		return fmt.Errorf("checking the pipe's server process %d: %w", pid, err)
	}
	sd, err := windows.GetSecurityInfo(h, windows.SE_KERNEL_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return fmt.Errorf("reading the pipe's owner: %w", err)
	}
	owner, _, err := sd.Owner()
	if err != nil || owner == nil {
		return fmt.Errorf("%w: the pipe has no owner", ErrUntrustedServer)
	}
	if owner.IsWellKnown(windows.WinLocalSystemSid) || owner.IsWellKnown(windows.WinBuiltinAdministratorsSid) {
		return nil
	}
	return fmt.Errorf("%w: the pipe is owned by %s", ErrUntrustedServer, owner.String())
}

// processUser returns the user process pid runs as.
func processUser(pid uint32) (*windows.SID, error) {
	p, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(p)
	var token windows.Token
	if err := windows.OpenProcessToken(p, windows.TOKEN_QUERY, &token); err != nil {
		return nil, err
	}
	defer token.Close()
	tu, err := token.GetTokenUser()
	if err != nil {
		return nil, err
	}
	return tu.User.Sid.Copy()
}
