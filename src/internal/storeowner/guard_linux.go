package storeowner

import (
	"errors"
	"fmt"
	"golang.org/x/sys/unix"
	"os"
	"path/filepath"
)

func openTable() (*os.File, error) {
	return legacyTable("/run/lock/goship2000-ownership-v1")
}

// Also coordinate with previous versions wherever they can start. Only an
// absent table in a restricted directory can be omitted. An existing table
// could be held by a running older version and must never be bypassed.
func legacyTable(path string) (*os.File, error) {
	flags := unix.O_RDWR | unix.O_NOFOLLOW | unix.O_CLOEXEC | unix.O_NONBLOCK
	fd, err := unix.Open(path, flags, 0)
	op := "open"
	if errors.Is(err, unix.ENOENT) {
		op = "create"
		fd, err = unix.Open(path, flags|unix.O_CREAT|unix.O_EXCL, 0666)
		switch {
		case err == nil:
			op = "initialise"
			if err = unix.Fchmod(fd, 0666); err != nil {
				unix.Close(fd)
			}
		case errors.Is(err, unix.EEXIST):
			op = "open"
			fd, err = unix.Open(path, flags, 0)
		case errors.Is(err, unix.EACCES), errors.Is(err, unix.EROFS), errors.Is(err, unix.ENOENT):
			if _, statErr := os.Lstat(path); os.IsNotExist(statErr) {
				return nil, nil
			}
		}
	}
	if err != nil {
		return nil, fmt.Errorf("%s %q: %w (check access to the shared lock directory)", op, path, err)
	}
	f := os.NewFile(uintptr(fd), path)
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		f.Close()
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("check %q: expected a regular file", path)
	}
	return f, nil
}

// Always lock real directories, including when /run/lock is writable.
// Directory inodes survive different XDG environments, bind aliases and
// private runtime mounts. Shared ancestors exclude nested writers. Reserve
// the nearest existing parent of a missing tree or replaceable file, so a
// mkdir or atomic publication cannot move a writer out from under its lock.
func (g *Guard) reserveTrees(trees []Tree) error {
	type claim struct {
		path  string
		write bool
	}
	claims := map[[2]uint64]claim{}
	for _, tree := range trees {
		write := tree.Write
		for p := filepath.Clean(tree.Path); ; p = filepath.Dir(p) {
			var st unix.Stat_t
			err := unix.Lstat(p, &st)
			if err == nil {
				switch st.Mode & unix.S_IFMT {
				case unix.S_IFDIR:
					id := [2]uint64{uint64(st.Dev), st.Ino}
					claims[id] = claim{p, write || claims[id].write}
					write = false
				case unix.S_IFREG:
				default:
					return fmt.Errorf("check ownership path %q: unexpected file type", p)
				}
			} else if !errors.Is(err, unix.ENOENT) {
				return fmt.Errorf("inspect ownership path %q: %w", p, err)
			}
			if p == "/" {
				break
			}
		}
	}
	for id, c := range claims {
		fd, err := unix.Open(c.path, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
		if err != nil {
			return fmt.Errorf("open ownership directory %q: %w (check directory read access)", c.path, err)
		}
		g.files = append(g.files, os.NewFile(uintptr(fd), c.path))
		var st unix.Stat_t
		if err = unix.Fstat(fd, &st); err != nil {
			return fmt.Errorf("inspect ownership directory %q: %w", c.path, err)
		}
		if uint64(st.Dev) != id[0] || st.Ino != id[1] {
			return fmt.Errorf("ownership directory %q changed during startup, retry", c.path)
		}
		how := unix.LOCK_SH
		if c.write {
			how = unix.LOCK_EX
		}
		if err = unix.Flock(fd, how|unix.LOCK_NB); err != nil {
			if errors.Is(err, unix.EWOULDBLOCK) {
				return fmt.Errorf("%w: lock directory %q: %w", ErrInUse, c.path, err)
			}
			return fmt.Errorf("lock ownership directory %q: %w (use a filesystem supporting file locks)", c.path, err)
		}
	}
	return nil
}
func lockRange(f *os.File, offset uint64, write bool) error {
	kind := int16(unix.F_RDLCK)
	if write {
		kind = unix.F_WRLCK
	}
	return unix.FcntlFlock(f.Fd(), unix.F_OFD_SETLK, &unix.Flock_t{Type: kind, Start: int64(offset), Len: 1})
}

func objectID(path string) (string, error) {
	var st unix.Stat_t
	if e := unix.Stat(path, &st); e != nil {
		return "", e
	}
	return fmt.Sprintf("@%x-%x", st.Dev, st.Ino), nil
}

func contended(err error) bool { return errors.Is(err, unix.EAGAIN) || errors.Is(err, unix.EACCES) }
