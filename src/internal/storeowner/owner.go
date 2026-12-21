// Package storeowner reserves the writable trees for one application lifetime.
// A guard covers the installation and any external stores. Shared
// ancestor ranges let independent siblings run while excluding nested writers.
package storeowner

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

var ErrInUse = errors.New("managed installation or store already in use")

type Tree struct {
	Path  string
	Write bool
}

// Acquire expects resolved absolute paths (including resolved existing parents
// of not-yet-created outputs). No application files are created here.
func Acquire(trees ...Tree) (*Guard, error) {
	return acquire(trees, openTable)
}

type Guard struct{ files []*os.File }

func (g *Guard) Close() error {
	var err error
	for _, f := range g.files {
		err = errors.Join(err, f.Close())
	}
	g.files = nil
	return err
}

func acquire(trees []Tree, table func() (*os.File, error)) (*Guard, error) {
	var g Guard
	ok := false
	defer func() {
		if !ok {
			g.Close()
		}
	}()
	f, err := table()
	if err != nil {
		return nil, fmt.Errorf("open application ownership guard: %w", err)
	}
	if f != nil {
		g.files = append(g.files, f)
	}
	claims := map[string]bool{}
	ids := map[string]string{}
	for _, t := range trees {
		p := filepath.Clean(t.Path)
		if !filepath.IsAbs(p) {
			return nil, fmt.Errorf("ownership requires absolute path: %s", p)
		}
		if runtime.GOOS == "windows" {
			p = strings.ToLower(p)
		}
		// Anchor relative claims to filesystem IDs as well as names so a bind
		// mount, drive mapping, or newly created descendant cannot split ownership.
		var below []string
		write := t.Write
		for {
			claims[p] = claims[p] || write
			below = append(below, p)
			id, cached := ids[p]
			if !cached {
				id, err = objectID(p)
				if err != nil && !os.IsNotExist(err) {
					return nil, err
				}
				ids[p] = id
			}
			if id != "" {
				for j, path := range below {
					rel, e := filepath.Rel(p, path)
					if e != nil {
						return nil, e
					}
					key := id + "/" + rel
					claims[key] = claims[key] || j == 0 && t.Write
				}
			}
			parent := filepath.Dir(p)
			if parent == p {
				break
			}
			p, write = parent, false
		}
	}
	if err := g.reserveTrees(trees); err != nil {
		return nil, err
	}
	if f != nil {
		for p, write := range claims {
			sum := sha256.Sum256([]byte(p))
			// Positive single-byte ranges, safely below the signed file-offset limit.
			offset := binary.LittleEndian.Uint64(sum[:8]) >> 2
			if err := lockRange(f, offset, write); err != nil {
				if contended(err) {
					return nil, fmt.Errorf("%w: %w", ErrInUse, err)
				}
				return nil, fmt.Errorf("lock ownership table %q: %w", f.Name(), err)
			}
		}
	}
	ok = true
	return &g, nil
}
