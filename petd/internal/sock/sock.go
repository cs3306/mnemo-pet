// Package sock creates the private Unix sockets petd talks over. Nothing in
// petd listens on the network: access is controlled by file permissions
// (directory 0700, socket 0600, both owned by the current user).
package sock

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// Dir returns the runtime directory holding petd's sockets.
// $PET_RUNTIME_DIR, else $XDG_RUNTIME_DIR/mnemo-pet, else a per-user dir in the temp dir.
func Dir() string {
	if v := os.Getenv("PET_RUNTIME_DIR"); v != "" {
		return v
	}
	if x := os.Getenv("XDG_RUNTIME_DIR"); x != "" {
		return filepath.Join(x, "mnemo-pet")
	}
	return filepath.Join(os.TempDir(), fmt.Sprintf("mnemo-pet-%d", os.Getuid()))
}

// Path returns the default path of the named socket.
func Path(name string) string { return filepath.Join(Dir(), name) }

// prepareDir makes sure dir exists, is a real directory (not a symlink), is
// owned by us and is not accessible to anybody else.
func prepareDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	fi, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !fi.IsDir() {
		return fmt.Errorf("%s is not a directory", dir)
	}
	if st, ok := fi.Sys().(*syscall.Stat_t); ok && int(st.Uid) != os.Getuid() {
		return fmt.Errorf("%s is owned by another user", dir)
	}
	if fi.Mode().Perm() != 0o700 {
		return os.Chmod(dir, 0o700)
	}
	return nil
}

// Listen creates a Unix socket at path (mode 0600). A socket left behind by a
// crashed process is replaced; if another petd still answers on it, Listen fails.
func Listen(path string) (net.Listener, error) {
	if err := prepareDir(filepath.Dir(path)); err != nil {
		return nil, err
	}
	if fi, err := os.Lstat(path); err == nil {
		if fi.Mode()&os.ModeSocket == 0 {
			return nil, fmt.Errorf("%s exists and is not a socket", path)
		}
		if c, err := net.DialTimeout("unix", path, time.Second); err == nil {
			c.Close()
			return nil, fmt.Errorf("another petd is already listening on %s", path)
		}
		os.Remove(path)
	}
	old := syscall.Umask(0o177)
	ln, err := net.Listen("unix", path)
	syscall.Umask(old)
	if err != nil {
		return nil, err
	}
	return ln, os.Chmod(path, 0o600)
}
