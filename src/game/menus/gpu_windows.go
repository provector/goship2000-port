//go:build !headless

package menus

import (
	"fmt"
	"golang.org/x/sys/windows"
	"math"
	"os"
	"strings"
	"unsafe"
)

// Busiest valid 3D engine for this PID only. If the driver exposes multiple
// adapter LUIDs for this process the attribution is ambiguous.
func gpuReader(string, string) (func() usageReading, func()) {
	dll := windows.NewLazySystemDLL("pdh.dll")
	open := dll.NewProc("PdhOpenQueryW")
	add := dll.NewProc("PdhAddEnglishCounterW")
	collect := dll.NewProc("PdhCollectQueryData")
	values := dll.NewProc("PdhGetFormattedCounterArrayW")
	release := dll.NewProc("PdhCloseQuery")
	for _, p := range []*windows.LazyProc{open, add, collect, values, release} {
		if p.Find() != nil {
			return nil, nil
		}
	}
	var query, counter uintptr
	if code, _, _ := open.Call(0, 0, uintptr(unsafe.Pointer(&query))); code != 0 {
		return nil, nil
	}
	close := func() { release.Call(query) }
	path, _ := windows.UTF16PtrFromString(`\GPU Engine(*)\Utilization Percentage`)
	if code, _, _ := add.Call(query, uintptr(unsafe.Pointer(path)), 0, uintptr(unsafe.Pointer(&counter))); code != 0 {
		close()
		return nil, nil
	}
	prefix := fmt.Sprintf("pid_%d_luid_", os.Getpid())
	type item struct {
		Name   *uint16
		Status uint32
		Value  float64
	}
	var buf []uint64
	primed := false
	return func() usageReading {
		if code, _, _ := collect.Call(query); code != 0 {
			return usageReading{}
		}
		if !primed {
			primed = true
			return usageReading{}
		}
		var size, n uint32
		const format = 0x200
		values.Call(counter, format, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&n)), 0)
		if size == 0 || size > 16<<20 {
			return usageReading{}
		}
		if int(size) > len(buf)*8 {
			buf = make([]uint64, (size+7)/8)
		}
		if code, _, _ := values.Call(counter, format, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&buf[0]))); code != 0 || uint64(n)*uint64(unsafe.Sizeof(item{})) > uint64(len(buf))*8 {
			return usageReading{}
		}
		device := ""
		peak := -1
		for _, q := range unsafe.Slice((*item)(unsafe.Pointer(&buf[0])), int(n)) {
			if q.Name == nil || q.Status > 1 || !(q.Value >= 0 && q.Value <= 100) {
				continue
			}
			name := windows.UTF16PtrToString(q.Name)
			if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, "_engtype_3D") {
				continue
			}
			id, _, ok := strings.Cut(name, "_eng_")
			if !ok {
				continue
			}
			if device != "" && device != id {
				return usageReading{}
			}
			device = id
			peak = max(peak, int(math.Round(q.Value)))
		}
		return measured(peak, false)
	}, close
}
