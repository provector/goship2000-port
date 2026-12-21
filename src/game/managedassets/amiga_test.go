package managedassets

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gitlab.com/mischmasch/lhago"

	"gunship2000-assets/game/amigaaudio"
	"gunship2000-assets/game/amigamusic"
	"gunship2000-assets/game/assets"
	"gunship2000-assets/game/configuration"
)

// Exercise the actual publication and both callers' shared lifecycle. A small
// generated PC cache keeps these tests independent of the commercial PC source.
func TestOptionalAudioLifecycle(t *testing.T) {
	root := t.TempDir()
	data, pcDir := filepath.Join(root, "store"), filepath.Join(root, "PC installation")
	amigaDir := filepath.Join(root, "original")
	for _, p := range []string{data, pcDir, amigaDir} {
		if err := os.Mkdir(p, 0700); err != nil {
			t.Fatal(err)
		}
	}
	cfg := configuration.DefaultConfig()
	cfg.OriginalSource, cfg.Original = configuration.OriginalCustom, pcDir
	paths := configuration.Paths{Directory: root, Original: pcDir, Assets: filepath.Join(root, "assets"), AssetsOrigin: "default-managed", Config: cfg}
	target := filepath.Join(data, amigaaudio.PackName)
	m := assets.Manifest{Generator: assets.PreparationGenerator, PreparationVersion: assets.PreparationVersion, SchemaVersion: assets.PreparedManifestSchema}
	header, err := assets.JsonBytes(m)
	if err != nil {
		t.Fatal(err)
	}
	s := Services{Load: func(p string) (*assets.OfficeAssets, error) {
		_, err := os.Stat(filepath.Join(p, "manifest.json"))
		return &assets.OfficeAssets{}, err
	}, Prepare: func(_, out string) (*assets.Manifest, error) {
		if err := os.Mkdir(out, 0700); err != nil {
			return nil, err
		}
		return &m, os.WriteFile(filepath.Join(out, "manifest.json"), header, 0600)
	}, Rename: os.Rename}
	call := func(rebuild bool, wantWarning bool) {
		t.Helper()
		pc, warning, err := EnsureWithOptionalAudio(paths, data, rebuild, io.Discard, s)
		if pc == nil || err != nil || (warning != "") != wantWarning {
			t.Fatalf("rebuild=%v, warning=%q, err=%v", rebuild, warning, err)
		}
	}
	// Scanning the PC installation would warn on this damaged archive, both
	// initially and when the previous generation identifies its PC source.
	if err := os.WriteFile(filepath.Join(pcDir, "unrelated.LHA"), []byte("damaged optional input"), 0600); err != nil {
		t.Fatal(err)
	}
	call(false, false)
	// Another installed game's well-formed LHA should produce no optional
	// preparation window or warning during ordinary PC startup.
	var archiveBytes bytes.Buffer
	w := lhago.NewWriter(&archiveBytes)
	member, err := w.Create("OtherGame/data/sound")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = member.Write([]byte("other data")); err != nil {
		t.Fatal(err)
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(amigaDir, "other.lha"), archiveBytes.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	s.Progress = func(p assets.PreparationProgress) { t.Errorf("unrelated LHA caused progress: %s", p.Stage) }
	call(false, false)
	s.Progress = nil
	bad := filepath.Join(amigaDir, "broken.LHA")
	if err := os.WriteFile(bad, []byte("damaged optional input"), 0600); err != nil {
		t.Fatal(err)
	}
	call(false, true)
	if _, err := os.Stat(target); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed optional preparation published %v", err)
	}
	t.Run("with verified AGA original", func(t *testing.T) {
		input := os.Getenv("GOSHIP_AMIGA_LHA")
		if input == "" {
			t.Skip("set GOSHIP_AMIGA_LHA to the supported private archive")
		}
		b, err := os.ReadFile(input)
		if err != nil {
			t.Fatal(err)
		}
		archive := filepath.Join(amigaDir, "Renamed audio.LhA")
		if err := os.WriteFile(archive, b, 0600); err != nil {
			t.Fatal(err)
		}
		call(false, false)
		first, err := os.ReadFile(target)
		if err != nil {
			t.Fatal(err)
		}
		if err := amigaaudio.Validate(target); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(archive); err != nil {
			t.Fatal(err)
		}
		// If warm reuse even reads the original directory, broken.LHA would warn.
		call(false, false)
		musicPath := filepath.Join(data, amigamusic.PackName)
		musicBefore, err := os.Stat(musicPath)
		if err != nil {
			t.Fatal(err)
		}
		call(true, true)
		musicAfter, err := os.Stat(musicPath)
		if err != nil || !os.SameFile(musicBefore, musicAfter) || !musicAfter.ModTime().Equal(musicBefore.ModTime()) {
			t.Fatal("failed explicit rebuild changed previous music pack", err)
		}
		if err := os.Remove(bad); err != nil {
			t.Fatal(err)
		}
		call(true, false)
		after, err := os.ReadFile(target)
		if err != nil || !bytes.Equal(first, after) {
			t.Fatalf("unavailable/failed rebuild lost good pack: %v", err)
		}
		if err := os.WriteFile(archive, b, 0600); err != nil {
			t.Fatal(err)
		}
		var stages []string
		s.Progress = func(p assets.PreparationProgress) { stages = append(stages, p.Stage) }
		call(true, false)
		if !strings.Contains(strings.Join(stages, "/"), "Prepare optional Amiga audio") || !strings.Contains(strings.Join(stages, "/"), "Preparing Amiga Sound Set") {
			t.Fatal(stages)
		}
		after, err = os.ReadFile(target)
		if err != nil || !bytes.Equal(first, after) {
			t.Fatalf("rebuild differs: %v", err)
		}
	})
}

func TestW65FreshMediaAndMusicOnlyReuse(t *testing.T) {
	for _, kind := range []string{"LHA", "ADF"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			data := filepath.Join(root, "data")
			dir := filepath.Join(root, "original")
			if err := os.MkdirAll(dir, 0700); err != nil {
				t.Fatal(err)
			}
			files := map[string]string{"original.lha": "GOSHIP_AMIGA_LHA"}
			if kind == "ADF" {
				files = map[string]string{"one.adf": "GOSHIP_AMIGA_ADF_FRONT", "three.adf": "GOSHIP_AMIGA_ADF_FLIGHT"}
			}
			for name, variable := range files {
				src := os.Getenv(variable)
				if src == "" {
					t.Skip("requires private " + variable)
				}
				b, err := os.ReadFile(src)
				if err != nil {
					t.Fatal(err)
				}
				if err = os.WriteFile(filepath.Join(dir, name), b, 0600); err != nil {
					t.Fatal(err)
				}
			}
			paths := configuration.Paths{Directory: root, Assets: filepath.Join(root, "pc-fixture"), Config: configuration.DefaultConfig()}
			services := Services{Load: func(string) (*assets.OfficeAssets, error) { return &assets.OfficeAssets{}, nil }}
			call := func() {
				t.Helper()
				var logs bytes.Buffer
				_, warning, err := EnsureWithOptionalAudio(paths, data, false, &logs, services)
				if err != nil || warning != "" {
					t.Fatal(logs.String(), warning, err)
				}
			}
			call()
			extra := filepath.Join(data, "extras", amigamusic.ExtraName)
			first, err := os.ReadFile(extra)
			if err != nil || assets.Hash(first) != "a08054b1346ad1585133f425969d2f8abf250549a7417cf8c9c1245055e24ae7" {
				t.Fatal("extra missing or different", err)
			}
			for name := range files {
				if err = os.Remove(filepath.Join(dir, name)); err != nil {
					t.Fatal(err)
				}
			}
			if err = os.Remove(filepath.Join(data, amigaaudio.PackName)); err != nil {
				t.Fatal(err)
			}
			if err = os.Remove(extra); err != nil {
				t.Fatal(err)
			}
			services.Progress = func(assets.PreparationProgress) { t.Fatal("rendering on reuse") }
			call()
			second, err := os.ReadFile(extra)
			if err != nil || !bytes.Equal(first, second) {
				t.Fatal("music-only reuse", err)
			}
		})
	}
}
