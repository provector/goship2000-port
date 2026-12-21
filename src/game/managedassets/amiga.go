package managedassets

import (
	"container/heap"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"gunship2000-assets/game/amigaaudio"
	"gunship2000-assets/game/amigamusic"
	"gunship2000-assets/game/assets"
	"gunship2000-assets/game/configuration"
	"gunship2000-assets/game/diagnostics"
)

// EnsureWithOptionalAudio runs under the same location ownership as startup and
// SETUP. Keep the optional pack in the writable data root, outside the PC cache
// generation that Rebuild Assets replaces.
func EnsureWithOptionalAudio(paths configuration.Paths, data string, rebuild bool, log io.Writer, services Services) (*assets.OfficeAssets, string, error) {
	pc, err := Ensure(paths, rebuild, log, services)
	if err != nil {
		return nil, "", err
	}
	if pc != nil && pc.Audio != nil {
		pc.Audio.AmigaAudioPath = filepath.Join(data, amigaaudio.PackName)
		pc.Audio.AmigaMusicPath = filepath.Join(data, amigamusic.PackName)
	}
	target := filepath.Join(data, amigaaudio.PackName)
	defer func() {
		if _, err := os.Lstat(filepath.Join(data, amigamusic.PackName)); errors.Is(err, os.ErrNotExist) {
			return
		}
		if err := amigamusic.ExportUnused(data); err != nil {
			diagnostics.Warn("assets", "Optional Amiga music extra", "error", err)
			fmt.Fprintf(log, "Optional Amiga music extra: %v\n", err)
		}
	}()
	music := func(source *amigaaudio.Prepared, force bool) error {
		built, err := amigamusic.Ensure(source, filepath.Join(data, amigamusic.PackName), force, func(done, total int) {
			if services.Progress != nil {
				stage := "Preparing Amiga Sound Set"
				if done == total-1 {
					stage = "Verifying Amiga Sound Set"
				}
				if done == total {
					stage = "Prepared Amiga Sound Set"
				}
				services.Progress(assets.PreparationProgress{Stage: stage, Completed: done, Total: total})
			}
		})
		if err == nil && built {
			fmt.Fprintf(log, "Prepared optional Amiga music from %s.\n", target)
		}
		return err
	}
	optionalResult := func(err error) (*assets.OfficeAssets, string, error) {
		if err == nil {
			return pc, "", nil
		}
		msg := fmt.Sprintf("Optional Amiga audio: %v", err)
		diagnostics.Warn("assets", "Optional Amiga audio preparation", "reason", err)
		fmt.Fprintln(log, msg)
		return pc, amigaWarningReason(err), nil
	}
	if !rebuild {
		if source, readErr := amigaaudio.Read(target); readErr == nil {
			return optionalResult(music(source, false))
		} else if !errors.Is(readErr, os.ErrNotExist) {
			diagnostics.Warn("assets", "Optional Amiga pack failed validation", "path", target, "reason", readErr)
			fmt.Fprintf(log, "Optional Amiga pack %s: %v\n", target, readErr)
		}
	}
	dir := paths.Config.AmigaDirectory(paths.Directory)
	location, acquireErr := prepareOptionalAudio(dir, target, services.Progress)
	if location != "" {
		diagnostics.Info("assets", "Prepared optional Amiga audio", "source", location, "pack", target)
		fmt.Fprintf(log, "Prepared optional Amiga audio from %s.\n", location)
	}
	source, readErr := amigaaudio.Read(target)
	if errors.Is(readErr, os.ErrNotExist) {
		musicPath := filepath.Join(data, amigamusic.PackName)
		if err := amigamusic.Validate(musicPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return optionalResult(errors.Join(amigaaudio.ProtectedDestination(musicPath, err), acquireErr))
		}
		return optionalResult(acquireErr)
	}
	if readErr != nil {
		return optionalResult(errors.Join(amigaaudio.ProtectedDestination(target, readErr), acquireErr))
	}
	return optionalResult(errors.Join(acquireErr, music(source, rebuild && acquireErr == nil)))
}

// Prefer a complete installation archive to a disk set. Any compatible
// source wins over errors in the other candidates, including unsupported
// editions installed beside it.
func prepareOptionalAudio(dir, target string, progress func(assets.PreparationProgress)) (string, error) {
	start := func() {
		if progress != nil {
			progress(assets.PreparationProgress{Stage: "Prepare optional Amiga audio", Total: 1})
		}
	}
	publish := func(banks map[string][]byte, source string) (string, error) {
		if err := amigaaudio.PrepareBanks(banks, target); err != nil {
			return "", fmt.Errorf("publish from %s: %w", source, err)
		}
		if progress != nil {
			progress(assets.PreparationProgress{Stage: "Prepared optional Amiga audio", Completed: 1, Total: 1})
		}
		return source, nil
	}
	var failures []error
	for _, ext := range []string{".lha", ".zip", ".adf"} {
		files, err := amigaFiles(dir, ext)
		if err != nil {
			var limit *discoveryLimit
			if errors.As(err, &limit) {
				diagnostics.Warn("assets", "Amiga media discovery limited", "reason", err)
			} else {
				failures = append(failures, err)
				continue
			}
		}
		if len(files) == 0 {
			continue
		}
		if ext == ".adf" {
			banks, err := amigaaudio.ReadADFBanks(files)
			if err == nil {
				start()
				return publish(banks, "ADF in "+dir)
			}
			if errors.Is(err, amigaaudio.ErrUnrelated) {
				err = fmt.Errorf("%w: no compatible audio banks on these disks", amigaaudio.ErrUnsupported)
			}
			failures = append(failures, fmt.Errorf("ADF in %s: %w", dir, err))
			continue
		}
		for _, name := range files {
			read, kind := amigaaudio.ReadLHABanks, "LHA"
			if ext == ".zip" {
				read, kind = amigaaudio.ReadZIPBanks, "ZIP"
			}
			banks, err := read(name, start)
			if err == nil {
				return publish(banks, kind+" "+name)
			}
			if !errors.Is(err, amigaaudio.ErrUnrelated) {
				failures = append(failures, fmt.Errorf("%s: %w", name, err))
			}
		}
	}
	return "", errors.Join(failures...)
}

// Keep filenames, OS errors and multiple candidate details in the log. The
// native startup warning and SETUP show a short actionable explanation.
func amigaWarningReason(err error) string {
	var destination *amigaaudio.DestinationError
	if errors.As(err, &destination) {
		return destination.Error()
	}
	switch {
	case errors.Is(err, amigaaudio.ErrECS):
		return "The earlier ECS edition has an incompatible flight sound bank."
	case errors.Is(err, amigaaudio.ErrDemo):
		return "The Amiga demo does not contain the compatible sound set."
	case errors.Is(err, amigaaudio.ErrInstaller):
		return "The WHDLoad installer archive contains no original game sound banks."
	case errors.Is(err, amigaaudio.ErrDiskFormat):
		return "The disk format is unsupported. Use compatible AGA disks or an installed-game archive."
	case errors.Is(err, amigaaudio.ErrUnsupported):
		return "A required front-end or flight sound bank is missing or incompatible."
	default:
		return "The sound set could not be read or prepared. See the startup log for details."
	}
}

func amigaFiles(dir, ext string) ([]string, error) {
	f, err := os.Open(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	paths := new(candidatePaths)
	count := 0
	for {
		entries, err := f.ReadDir(128)
		for _, entry := range entries {
			suffix := strings.ToLower(filepath.Ext(entry.Name()))
			if (suffix == ext || ext == ".lha" && suffix == ".lzh") && entry.Type().IsRegular() {
				count++
				name := filepath.Join(dir, entry.Name())
				if paths.Len() < 256 {
					heap.Push(paths, name)
				} else if name < (*paths)[0] {
					(*paths)[0] = name
					heap.Fix(paths, 0)
				}
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
	}
	slices.Sort(*paths)
	if count > 256 {
		return *paths, &discoveryLimit{dir, ext, count}
	}
	return *paths, nil
}

// Keep the lexically first candidates regardless of directory enumeration order.
// The scan retains at most 256 paths per format and bounds decoding attempts.
type candidatePaths []string

func (p candidatePaths) Len() int           { return len(p) }
func (p candidatePaths) Less(i, j int) bool { return p[i] > p[j] }
func (p candidatePaths) Swap(i, j int)      { p[i], p[j] = p[j], p[i] }
func (p *candidatePaths) Push(v any)        { *p = append(*p, v.(string)) }
func (p *candidatePaths) Pop() any          { n := len(*p) - 1; v := (*p)[n]; *p = (*p)[:n]; return v }

type discoveryLimit struct {
	directory, extension string
	count                int
}

func (e *discoveryLimit) Error() string {
	return fmt.Sprintf("%s contains %d %s candidates; inspecting the first 256 in filename order", e.directory, e.count, e.extension)
}
