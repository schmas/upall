//go:build unix

package update

import (
	"fmt"
	"os"
	"os/user"
	"syscall"
)

// checkSafeExeDir refuses to replace a binary that lives somewhere another
// user could tamper with: a world-writable install directory, a directory
// writable by a shared group (the caller's own private group is fine), or one
// owned by a different uid (not ours to manage). Both cases point at a manual
// reinstall — deliberately never at sudo, which would turn a permission
// boundary into a root-level write.
//
// This is a sanity gate, not a TOCTOU defense: it runs once, before a download
// that takes seconds, and inspects only the immediate parent directory.
func checkSafeExeDir(dir string) error {
	fi, err := os.Stat(dir)
	if err != nil {
		return fmt.Errorf("update: stat %s: %w", dir, err)
	}
	if !fi.IsDir() {
		return fmt.Errorf("update: %s is not a directory", dir)
	}
	perm := fi.Mode().Perm()
	st, ok := fi.Sys().(*syscall.Stat_t)
	if perm&0o002 != 0 {
		return fmt.Errorf("update: %s is world-writable; upall will not replace itself there — reinstall manually (chezmoi apply --refresh-externals, or go install)", dir)
	}
	// Group-writable is normal under umask 002 with user-private groups (the
	// Debian/Ubuntu default), so accept it only when the directory's group is
	// the caller's own private group. Any other group may have other members.
	if perm&0o020 != 0 && (!ok || !isOwnPrivateGroup(st.Gid)) {
		return fmt.Errorf("update: %s is group-writable by a shared group; upall will not replace itself there — reinstall manually (chezmoi apply --refresh-externals, or go install)", dir)
	}
	if !ok {
		// Unknown platform detail; the permission checks above still applied.
		return nil
	}
	if uid := os.Getuid(); int(st.Uid) != uid {
		return fmt.Errorf("update: %s is owned by uid %d, not the current user (uid %d); upall will not replace itself there — reinstall manually (chezmoi apply --refresh-externals, or go install)", dir, st.Uid, uid)
	}
	return nil
}

// isOwnPrivateGroup reports whether gid is the current user's primary group and
// that group is a user-private group (named after the user).
func isOwnPrivateGroup(gid uint32) bool {
	if int(gid) != os.Getgid() {
		return false
	}
	u, err := user.Current()
	if err != nil {
		return false
	}
	g, err := user.LookupGroupId(u.Gid)
	if err != nil {
		return false
	}
	return g.Name == u.Username
}
