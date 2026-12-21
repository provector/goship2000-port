package configuration

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	High = "Prefer High Performance"
	Low  = "Prefer Power Saving"
)

type Adapter struct {
	Name, PCI, Vendor, Busy string
	Boot                    bool
}

func (a Adapter) Prime() string {
	return "pci-" + strings.NewReplacer(":", "_", ".", "_").Replace(a.PCI)
}
func Adapters() []Adapter {
	if runtime.GOOS != "linux" {
		return nil
	}
	nodes, _ := filepath.Glob("/sys/class/drm/renderD*/device")
	var out []Adapter
	for _, p := range nodes {
		device, e := filepath.EvalSymlinks(p)
		if e != nil {
			continue
		}
		name := filepath.Base(device)
		if len(name) != 12 || name[4] != ':' || name[7] != ':' || name[10] != '.' {
			continue
		}
		read := func(file string) string {
			b, _ := os.ReadFile(filepath.Join(p, file))
			return strings.TrimSpace(string(b))
		}
		vendor := map[string]string{"0x10de": "NVIDIA", "0x1002": "AMD", "0x8086": "Intel"}[read("vendor")]
		if vendor == "" {
			continue
		}
		out = append(out, Adapter{vendor + " " + name, name, vendor, filepath.Join(p, "gpu_busy_percent"), read("boot_vga") == "1"})
	}
	return out
}
func AdapterChoices() []string {
	a := []string{"Automatic", High, Low}
	if cards := Adapters(); len(cards) > 1 {
		for _, c := range cards {
			a = append(a, c.Name)
		}
	}
	return a
}

// These are preferences, not promises. Only infer the two roles when the
// boot/non-boot distinction is unambiguous. Never select by unstable cardN.
func (g GraphicsDevice) PrimeEnv(cards []Adapter) map[string]string {
	if len(cards) < 2 {
		return nil
	}
	for _, k := range []string{"DRI_PRIME", "__GLX_VENDOR_LIBRARY_NAME", "__NV_PRIME_RENDER_OFFLOAD", "__NV_PRIME_RENDER_OFFLOAD_PROVIDER", "MESA_LOADER_DRIVER_OVERRIDE", "LIBGL_ALWAYS_SOFTWARE"} {
		if _, ok := os.LookupEnv(k); ok {
			return nil
		}
	}
	for _, c := range cards {
		if c.Name != g.Adapter && !(len(cards) == 2 && cards[0].Boot != cards[1].Boot && (g.Adapter == High && !c.Boot || g.Adapter == Low && c.Boot)) {
			continue
		}
		if c.Vendor == "NVIDIA" {
			if c.Boot {
				return nil
			}
			return map[string]string{"__NV_PRIME_RENDER_OFFLOAD": "1", "__GLX_VENDOR_LIBRARY_NAME": "nvidia"}
		}
		return map[string]string{"DRI_PRIME": c.Prime()}
	}
	return nil
}
