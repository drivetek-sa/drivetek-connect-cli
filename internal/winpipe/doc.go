// Package winpipe dials the Drivetek Connect desktop app's Windows named
// pipes and makes sure the desktop app's SYSTEM services serve them before
// anything is sent or read. It has code only on Windows, apart from the
// path comparison in ntpath.go, which is plain string handling.
package winpipe
