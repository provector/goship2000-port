package amigamusic

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"gunship2000-assets/internal/playerfile"
	"gunship2000-assets/internal/userpack"
)

const ExtraName = "Unused Amiga AGA Track.flac"

// ExportUnused publishes the unused V3.32 bank composition from verified pack
// pages. The accepted format and render have one deterministic standalone file.
func ExportUnused(data string) error {
	dir := filepath.Join(data, "extras")
	path := filepath.Join(dir, ExtraName)
	if info, err := os.Lstat(dir); err == nil && !info.IsDir() {
		return fmt.Errorf("extras path is not a directory: %s", dir)
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if info, err := os.Lstat(path); err == nil {
		if info.Mode().IsRegular() && info.Size() == extraSize {
			f, err := os.Open(path)
			if err != nil {
				return err
			}
			defer f.Close()
			h := sha256.New()
			if _, err = io.CopyN(h, f, extraSize); err != nil {
				return err
			}
			if fmt.Sprintf("%x", h.Sum(nil)) == extraSHA256 {
				return nil
			}
		}
		return fmt.Errorf("existing file preserved at %s; move it to export the prepared track", path)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := Validate(filepath.Join(data, PackName)); err != nil {
		return err
	}
	pack, err := OpenPlayback(filepath.Join(data, PackName))
	if err != nil {
		return err
	}
	defer pack.Close()
	t := pack.tracks[1]
	if t.Frames != 1581426 || t.PCM != "b47e82a69cb49a7b3899795ce4eabe49b90fe193700ce278cb5ff4c09d05ba8a" {
		return errors.New("unexpected DW Song 01 render")
	}
	raw := make([]byte, 0, t.Frames*4)
	for i := range t.Pages {
		page, err := pack.ReadPage(1, i)
		if err != nil {
			return err
		}
		raw = append(raw, page...)
	}
	if fingerprint(raw) != t.PCM {
		return errors.New("DW Song 01 PCM checksum differs")
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".unused-track-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	// Wrapping the file as a plain writer preserves the exact STREAMINFO supplied
	// by writeStereoFLAC (including its PCM MD5).
	err = writeStereoFLAC(struct{ io.Writer }{tmp}, raw)
	if err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err = playerfile.MoveNew(tmp.Name(), path); err != nil {
		return err
	}
	return userpack.SyncDir(dir)
}

const extraSize int64 = 3726002
const extraSHA256 = "a08054b1346ad1585133f425969d2f8abf250549a7417cf8c9c1245055e24ae7"
