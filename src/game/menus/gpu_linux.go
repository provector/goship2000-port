//go:build !headless

package menus

import (
	"github.com/ebitengine/purego"
	"gunship2000-assets/game/configuration"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func requestAdapter(g configuration.GraphicsDevice) {
	cards := configuration.Adapters()
	env := g.PrimeEnv(cards)
	slog.Info("graphics request", "adapter", g.Adapter, "devices", cards, "prime", env)
	if len(env) == 0 {
		return
	}
	// CGO_ENABLED=0. GLFW and GLVND read libc's environment, not Go's copy.
	p, e := purego.Dlsym(purego.RTLD_DEFAULT, "setenv")
	if e != nil {
		return
	}
	var set func(string, string, int32) int32
	purego.RegisterFunc(&set, p)
	for k, v := range env {
		if set(k, v, 0) != 0 {
			slog.Warn("PRIME request failed", "key", k)
		}
	}
}

func gpuReader(vendor, name string) (func() usageReading, func()) {
	if strings.Contains(vendor, "NVIDIA") {
		return nvidiaReader(name)
	}
	cards := configuration.Adapters()
	if len(cards) == 1 && cards[0].Vendor != "" && strings.Contains(strings.ToUpper(vendor+" "+name), strings.ToUpper(cards[0].Vendor)) {
		var prev map[string]engine
		var last time.Time
		return func() usageReading {
			engines := processEngines(cards[0].PCI)
			now := time.Now()
			reading := engineDelta(prev, engines, now.Sub(last))
			last, prev = now, engines
			if reading.valid {
				return reading
			}
			b, e := os.ReadFile(cards[0].Busy)
			if e != nil {
				return usageReading{}
			}
			n, e := strconv.Atoi(strings.TrimSpace(string(b)))
			if e != nil {
				return usageReading{}
			}
			return measured(n, true)
		}, nil
	}
	return nil, nil
}

// NVML can omit OpenGL clients. A unique renderer name match is
// required even if there is only one discrete card in the system.
func nvidiaReader(renderer string) (func() usageReading, func()) {
	h, e := purego.Dlopen("libnvidia-ml.so.1", purego.RTLD_LOCAL|purego.RTLD_NOW)
	if e != nil {
		return nil, nil
	}
	var init, shutdown func() int32
	var count func(*uint32) int32
	var handle func(uint32, *uintptr) int32
	var name func(uintptr, *byte, uint32) int32
	var usage func(uintptr, *[2]uint32) int32
	for key, fn := range map[string]any{"Init_v2": &init, "Shutdown": &shutdown, "DeviceGetCount_v2": &count, "DeviceGetHandleByIndex_v2": &handle, "DeviceGetName": &name, "DeviceGetUtilizationRates": &usage} {
		p, e := purego.Dlsym(h, "nvml"+key)
		if e != nil {
			purego.Dlclose(h)
			return nil, nil
		}
		purego.RegisterFunc(fn, p)
	}
	if init() != 0 {
		purego.Dlclose(h)
		return nil, nil
	}
	close := func() { shutdown(); purego.Dlclose(h) }
	var n uint32
	var active uintptr
	if count(&n) == 0 {
		for i := range n {
			var d uintptr
			var buf [128]byte
			if handle(i, &d) != 0 || name(d, &buf[0], 128) != 0 {
				continue
			}
			model := strings.TrimRight(string(buf[:]), "\x00")
			if model != "" && strings.EqualFold(strings.Split(renderer, "/")[0], model) {
				if active != 0 {
					close()
					return nil, nil
				}
				active = d
			}
		}
	}
	if active == 0 {
		close()
		return nil, nil
	}
	var get func(uintptr, *nvProcess, *uint32, uint64) int32
	if fn, err := purego.Dlsym(h, "nvmlDeviceGetProcessUtilization"); err == nil {
		purego.RegisterFunc(&get, fn)
	}
	var samples [256]nvProcess
	var cursor uint64
	pid := uint32(os.Getpid())
	return func() usageReading {
		if get != nil {
			n := uint32(len(samples))
			now := uint64(time.Now().UnixMicro())
			if cursor == 0 || cursor+2500000 < now {
				cursor = now - 2500000
			}
			if get(active, &samples[0], &n, cursor) == 0 && n <= uint32(len(samples)) {
				var hit nvProcess
				for _, q := range samples[:n] {
					if q.Stamp <= now && q.Stamp > cursor && q.PID == pid && q.Stamp > hit.Stamp && q.SM <= 100 {
						hit = q
					}
				}
				if hit.Stamp > 0 {
					cursor = hit.Stamp
					v := measured(int(hit.SM), false)
					v.stamp = time.UnixMicro(int64(hit.Stamp))
					return v
				}
			}
		}
		var p [2]uint32
		if usage(active, &p) != 0 {
			return usageReading{}
		}
		return measured(int(p[0]), true)
	}, close
}

type nvProcess struct {
	PID                          uint32
	Stamp                        uint64
	SM, Memory, Encoder, Decoder uint32
}

type engine struct{ ns, capacity uint64 }

// Each DRM client can be duplicated across FDs. Use its newest cumulative
// reading once. Omit cycle-only data, copy/video queues and other devices.
func processEngines(pci string) map[string]engine {
	clients := map[string]engine{}
	if pci == "" {
		return clients
	}
	entries, _ := os.ReadDir("/proc/self/fd")
	for _, file := range entries {
		link, _ := os.Readlink(filepath.Join("/proc/self/fd", file.Name()))
		if !strings.HasPrefix(link, "/dev/dri/") {
			continue
		}
		buf, e := os.ReadFile(filepath.Join("/proc/self/fdinfo", file.Name()))
		if e != nil {
			continue
		}
		parseEngines(string(buf), pci, clients)
	}
	return clients
}
func parseEngines(info, pci string, clients map[string]engine) {
	fields := map[string]string{}
	for line := range strings.SplitSeq(info, "\n") {
		k, v, ok := strings.Cut(line, ":")
		if ok {
			fields[k] = strings.TrimSpace(v)
		}
	}
	id := fields["drm-client-id"]
	if id == "" || fields["drm-pdev"] != pci {
		return
	}
	for _, k := range []string{"gfx", "render", "3d"} {
		v, ok := strings.CutSuffix(fields["drm-engine-"+k], " ns")
		if !ok {
			continue
		}
		ns, e := strconv.ParseUint(v, 10, 64)
		if e != nil {
			continue
		}
		capacity := uint64(1)
		if raw := fields["drm-engine-capacity-"+k]; raw != "" {
			capacity, e = strconv.ParseUint(raw, 10, 32)
			if e != nil || capacity == 0 {
				continue
			}
		}
		if key := k + ":" + id; clients[key].ns <= ns {
			clients[key] = engine{ns, capacity}
		}
	}
}
func engineDelta(before, after map[string]engine, dt time.Duration) usageReading {
	if dt < 250*time.Millisecond || dt > 3*time.Second || len(after) == 0 || len(after) != len(before) {
		return usageReading{}
	}
	busy := map[string]float64{}
	peak := 0.
	for key, n := range after {
		old, ok := before[key]
		if !ok || n.capacity != old.capacity || n.ns < old.ns {
			return usageReading{}
		}
		family, _, _ := strings.Cut(key, ":")
		busy[family] += float64(n.ns-old.ns) / float64(n.capacity) / float64(dt)
		peak = max(peak, busy[family])
	}
	if peak > 1.05 {
		return usageReading{}
	}
	return measured(min(100, int(math.Round(100*peak))), false)
}
