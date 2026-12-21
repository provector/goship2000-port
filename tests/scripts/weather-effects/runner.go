//go:build devtools

// Developer weather launcher. The game owns the missions and schedules.
package main

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"gunship2000-assets/game/configuration"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

//go:embed cases.txt
var cases string

//go:embed recording.json
var recording []byte

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "Weather demo:", err)
		var e *exec.ExitError
		if errors.As(err, &e) && e.ExitCode() > 0 {
			os.Exit(e.ExitCode())
		}
		os.Exit(1)
	}
}

var extra = map[string]string{
	"longbow-modern": "gl2-cockpit-1", "longbow-original": "gl2-cockpit-1", "gps": "gl2-cockpit-0", "briefing": "weather-13-excellent", "armorer": "gl2-armorer", "snow-coast": "gl2-coast-EURO7", "sand-coast": "gl2-coast-GULF5",
	"storm-original": "weather-07-limited", "storm-enhanced": "weather-07-limited", "storm-combined": "weather-07-limited", "phil-rain": "weather-06-limited", "phil-fog-rain": "weather-09-limited", "fog-altitude": "weather-03-limited",
}

func run(args []string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	root := filepath.Dir(exe)
	engine := filepath.Join(root, "runtime")
	game, setup, isolated := "gs2000-visibility.exe", "setup.exe", "settings"
	if _, err := os.Stat(engine); os.IsNotExist(err) {
		engine = filepath.Join(root, "package")
		game, setup, isolated = "../gs2000-visibility", "setup", "store"
	}
	key, quiet, selected := "", "0", ""
	var clean bool
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--list":
			fmt.Print(cases)
			return nil
		case "--quiet-rain":
			quiet = "1"
		case "--isolated":
			clean = true
		case "--store":
			i++
			if i >= len(args) || !filepath.IsAbs(args[i]) {
				return errors.New("use --store with an absolute player directory")
			}
			selected = filepath.Clean(args[i])
		default:
			if key != "" {
				return errors.New("choose one case")
			}
			key = args[i]
		}
	}
	if key == "" {
		fmt.Print(cases)
		return nil
	}
	if clean && selected != "" {
		return errors.New("choose --store or --isolated")
	}
	ordinary := key == "--setup" || key == "--game"
	route := extra[key]
	if !ordinary && route == "" {
		for _, row := range strings.Split(cases, "\n") {
			if id, _, ok := strings.Cut(row, " "); ok && id == key {
				route = "weather-" + key
				break
			}
		}
		if route == "" {
			return fmt.Errorf("unknown case %q. Use --list", key)
		}
	}
	source := "platform / SETUP Saves Location"
	if clean {
		selected = filepath.Join(root, isolated)
		source = "isolated kit"
	} else if selected != "" {
		source = "portable override"
	} else if os.Getenv("GOSHIP2000_DATA_DIR") != "" {
		source = "player environment"
	}
	store := selected
	if store == "" {
		store, err = configuration.DataChoice(engine, "")
		if err != nil {
			return errors.New("cannot resolve player configuration. Check Saves Location or use --isolated")
		}
	}
	pack := filepath.Join(store, configuration.Filename)
	if _, err := os.Stat(pack); os.IsNotExist(err) {
		if ordinary {
			source += " (initial setup)"
		} else if selected != "" || os.Getenv("GOSHIP2000_DATA_DIR") != "" {
			return errors.New("no configuration in selected store. Run SETUP with the same options first")
		} else {
			store = filepath.Join(root, isolated)
			pack = filepath.Join(store, configuration.Filename)
			source = "no local profile, isolated kit defaults"
		}
	}
	fmt.Println("Developer settings source", source)
	// Ordinary execution keeps the platform locator and normal ownership checks.
	// Never forward a demo force or redirect a demo save back to the source.
	var env []string
	for _, item := range os.Environ() {
		k, _, _ := strings.Cut(item, "=")
		up := strings.ToUpper(k)
		if strings.HasPrefix(up, "GOSHIP2000_TRIAL_") || up == "GOSHIP2000_DRY_AUDIO" || up == "GOSHIP2000_DATA_DIR" {
			continue
		}
		if !ordinary && (strings.HasPrefix(up, "GOSHIP2000_") || strings.HasPrefix(up, "GS2000_") || up == "RAYLIB_NO_EMBED") {
			continue
		}
		env = append(env, item)
	}
	start := func(cmd *exec.Cmd) error {
		cmd.Dir = engine
		cmd.Env = env
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		return cmd.Run()
	}
	if ordinary {
		if selected != "" || os.Getenv("GOSHIP2000_DATA_DIR") != "" {
			env = append(env, "GOSHIP2000_DATA_DIR="+store)
		}
		if key == "--setup" {
			return start(exec.Command(filepath.Join(engine, setup)))
		}
		return start(exec.Command(filepath.Join(engine, game)))
	}
	assets := filepath.Join(engine, "assets")
	for _, name := range []string{"core", "audio", "intro"} {
		if info, err := os.Stat(filepath.Join(assets, name+".g2pak")); err != nil || !info.Mode().IsRegular() {
			return errors.New("prepare your assets with isolated SETUP and game or copy your prepared assets to runtime/assets first")
		}
	}
	sessions := filepath.Join(root, ".sessions")
	if err := os.MkdirAll(sessions, 0700); err != nil {
		return err
	}
	temp, err := os.MkdirTemp(sessions, "w-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)
	local := filepath.Join(temp, "flight")
	if err = os.Mkdir(local, 0700); err != nil {
		return err
	}
	if err = sessionConfig(pack, local, engine, key); err != nil {
		return fmt.Errorf("copy demo preferences: %w", err)
	}
	// Optional prepared audio belongs to the source store. Keep even audio
	// recovery and preparation writes inside the disposable copy.
	for _, name := range []string{"amiga-audio.g2pak", "amiga-music.g2pak"} {
		if err = copyAudio(store, local, name); err != nil {
			return err
		}
	}
	env = append(env, "GOSHIP2000_DATA_DIR="+local, "GOSHIP2000_DRY_AUDIO="+quiet,
		"APPDATA="+temp, "LOCALAPPDATA="+temp, "TMP="+temp, "TEMP="+temp, "TMPDIR="+temp, "XDG_CACHE_HOME="+temp, "XDG_CONFIG_HOME="+temp)
	if key == "snow-coast" {
		env = append(env, "GOSHIP2000_TRIAL_WEATHER=Snow")
	}
	if key == "sand-coast" {
		env = append(env, "GOSHIP2000_TRIAL_WEATHER=Sandstorm")
	}
	return start(exec.Command(filepath.Join(engine, game), "dev", "-scenario", route, "-app-dir", local, "-assets", assets, "-width", "1600", "-height", "1200"))
}
func copyAudio(src, dst, name string) error {
	f, err := os.Open(filepath.Join(src, name))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	out, err := os.OpenFile(filepath.Join(dst, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, f)
	return errors.Join(err, out.Close())
}

func sessionConfig(pack, store, engine, keyID string) error {
	src, err := zip.OpenReader(pack)
	if err != nil {
		return err
	}
	defer src.Close()
	var buf bytes.Buffer
	dst := zip.NewWriter(&buf)
	for _, key := range []string{"format.json", "controls.json", "gps_codes.json", "settings.json"} {
		f, err := src.Open(key)
		if err != nil {
			return err
		}
		b, err := io.ReadAll(f)
		f.Close()
		if err != nil {
			return err
		}
		if key == "settings.json" {
			b, err = configure(b, engine, keyID)
			if err != nil {
				return err
			}
		}
		to, err := dst.CreateHeader(&zip.FileHeader{Name: key, Method: zip.Store})
		if err != nil {
			return err
		}
		if _, err = to.Write(b); err != nil {
			return err
		}
	}
	if err = dst.Close(); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(store, "config.g2pak"), buf.Bytes(), 0600)
}

func configure(data []byte, engine, keyID string) ([]byte, error) {
	var settings, preset map[string]any
	if err := json.Unmarshal(data, &settings); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(recording, &preset); err != nil {
		return nil, err
	}
	runtime, ok := settings["runtime"].(map[string]any)
	if !ok {
		return nil, errors.New("missing runtime settings")
	}
	for k, v := range preset {
		if k == "runtime" {
			for field, val := range v.(map[string]any) {
				runtime[field] = val
			}
		} else {
			settings[k] = v
		}
	}
	settings["assets"] = filepath.Join(engine, "assets")
	settings["original"] = filepath.Join(engine, "original")
	settings["original_custom"] = settings["original"]
	settings["original_source"] = "custom"
	settings["amiga_installation"] = ""
	settings["legacy_copy_protection"] = false
	settings["saves"] = "saves"
	settings["modern_longbow"] = keyID != "longbow-original"
	settings["fullscreen"] = false
	if keyID == "storm-original" || keyID == "storm-combined" {
		mode := "Original"
		if keyID == "storm-combined" {
			mode = "Combined"
		}
		settings["graphics_device"].(map[string]any)["weather"].(map[string]any)["mode"] = mode
	}
	return json.Marshal(settings)
}
