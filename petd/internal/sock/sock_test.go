package sock

import (
	"os"
	"path/filepath"
	"testing"
)

func TestListenIsPrivateAndRefusesSecondInstance(t *testing.T) {
	p := filepath.Join(t.TempDir(), "run", "p.sock")
	ln, err := Listen(p)
	if err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o600 {
		t.Fatalf("socket mode %v", fi.Mode().Perm())
	}
	if fi, _ := os.Stat(filepath.Dir(p)); fi.Mode().Perm() != 0o700 {
		t.Fatalf("dir mode %v", fi.Mode().Perm())
	}
	if _, err := Listen(p); err == nil {
		t.Fatal("second listener on a live socket must fail")
	}
	ln.Close()
	os.Remove(p)
}

func TestStaleSocketIsReplaced(t *testing.T) {
	p := filepath.Join(t.TempDir(), "p.sock")
	ln, err := Listen(p)
	if err != nil {
		t.Fatal(err)
	}
	ln.(interface{ SetUnlinkOnClose(bool) }).SetUnlinkOnClose(false)
	ln.Close() // leaves the file behind, like a crash
	if _, err := os.Stat(p); err != nil {
		t.Fatal("expected leftover socket file")
	}
	ln2, err := Listen(p)
	if err != nil {
		t.Fatalf("stale socket must be replaced: %v", err)
	}
	ln2.Close()
}

func TestRefusesNonSocket(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f")
	os.WriteFile(p, []byte("x"), 0o600)
	if _, err := Listen(p); err == nil {
		t.Fatal("must not clobber a regular file")
	}
}

func TestDirPrefersEnv(t *testing.T) {
	t.Setenv("PET_RUNTIME_DIR", "/x/y")
	if Dir() != "/x/y" {
		t.Fatal(Dir())
	}
	t.Setenv("PET_RUNTIME_DIR", "")
	t.Setenv("XDG_RUNTIME_DIR", "/run/user/1")
	if Dir() != "/run/user/1/mnemo-pet" {
		t.Fatal(Dir())
	}
}
