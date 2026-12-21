//go:build !headless && !linux && !windows

package menus

func gpuReader(string, string) (func() usageReading, func()) { return nil, nil }
