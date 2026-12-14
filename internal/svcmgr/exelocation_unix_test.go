//go:build linux || darwin

package svcmgr

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckRootOnlyPath(t *testing.T) {
	uid := uint32(os.Getuid())
	root := t.TempDir()
	if err := os.Chmod(root, 0o755); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "bin")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dir, "drivetek-connect")
	if err := os.WriteFile(exe, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Owned by the expected owner and writable only by it: accepted.
	if err := checkRootOnlyPath(exe, root, uid); err != nil {
		t.Fatalf("clean path refused: %v", err)
	}

	// Owned by someone else (the test user, when root is expected).
	if uid != 0 {
		if err := checkRootOnlyPath(exe, root, 0); err == nil || !strings.Contains(err.Error(), "not root") {
			t.Fatalf("user-owned path accepted for root: %v", err)
		}
	}

	// A group- or world-writable file or folder on the way up.
	for _, tc := range []struct {
		path string
		mode os.FileMode
	}{
		{exe, 0o775},
		{exe, 0o757},
		{dir, 0o775},
		{root, 0o777},
	} {
		orig, _ := os.Stat(tc.path)
		if err := os.Chmod(tc.path, tc.mode); err != nil {
			t.Fatal(err)
		}
		err := checkRootOnlyPath(exe, root, uid)
		if err == nil || !strings.Contains(err.Error(), tc.path) {
			t.Errorf("%s with mode %o: %v", tc.path, tc.mode, err)
		}
		if err := os.Chmod(tc.path, orig.Mode().Perm()); err != nil {
			t.Fatal(err)
		}
	}

	// A symlink on the path is refused, not followed.
	link := filepath.Join(root, "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	if err := checkRootOnlyPath(filepath.Join(link, "drivetek-connect"), root, uid); err == nil ||
		!strings.Contains(err.Error(), "symlink") {
		t.Fatalf("symlinked folder accepted: %v", err)
	}

	// A relative path, or one outside stop.
	if err := checkRootOnlyPath("bin/drivetek-connect", root, uid); err == nil {
		t.Fatal("relative path accepted")
	}
	if err := checkRootOnlyPath(exe, filepath.Join(root, "elsewhere"), uid); err == nil {
		t.Fatal("path outside stop accepted")
	}
}

// A sticky folder its system group may write, like /nix/store
// (root:nixbld 1775), is accepted once, with a strict path below it.
func TestCheckRootOnlyPathSharedStore(t *testing.T) {
	uid := uint32(os.Getuid())
	gid := uint32(os.Getgid())
	orig := groupName
	t.Cleanup(func() { groupName = orig })
	groupName = func(g uint32) (string, error) {
		if g == gid {
			return "nixbld", nil
		}
		return "users", nil
	}

	root := t.TempDir()
	if err := os.Chmod(root, 0o755); err != nil {
		t.Fatal(err)
	}
	store := filepath.Join(root, "store")
	pkg := filepath.Join(store, "abc-drivetek-connect", "bin")
	if err := os.MkdirAll(pkg, 0o755); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(pkg, "drivetek-connect")
	if err := os.WriteFile(exe, []byte("x"), 0o555); err != nil {
		t.Fatal(err)
	}
	chmod := func(p string, m os.FileMode) {
		t.Helper()
		if err := os.Chmod(p, m); err != nil {
			t.Fatal(err)
		}
	}

	chmod(store, 0o775|os.ModeSticky)
	if err := checkRootOnlyPath(exe, root, uid); err != nil {
		t.Fatalf("sticky store writable by nixbld refused: %v", err)
	}

	// Not sticky: the group could rename what is in it.
	chmod(store, 0o775)
	if err := checkRootOnlyPath(exe, root, uid); err == nil {
		t.Error("non-sticky group-writable folder accepted")
	}

	// Writable by others, even sticky (like /tmp).
	chmod(store, 0o777|os.ModeSticky)
	if err := checkRootOnlyPath(exe, root, uid); err == nil {
		t.Error("sticky world-writable folder accepted")
	}

	// Another group.
	chmod(store, 0o775|os.ModeSticky)
	groupName = func(uint32) (string, error) { return "users", nil }
	if err := checkRootOnlyPath(exe, root, uid); err == nil {
		t.Error("sticky folder writable by a non-system group accepted")
	}
	groupName = func(uint32) (string, error) { return "nixbld", nil }

	// Something below it not strict, even another such folder.
	chmod(pkg, 0o775|os.ModeSticky)
	if err := checkRootOnlyPath(exe, root, uid); err == nil {
		t.Error("a second shared folder below the store accepted")
	}
	chmod(pkg, 0o755)

	// The binary itself is never the shared folder.
	chmod(exe, 0o575)
	if err := checkRootOnlyPath(exe, root, uid); err == nil {
		t.Error("group-writable binary accepted")
	}
}
