//go:build !linux && !darwin && !windows

package safezip

func diskFree(string) (uint64, bool) { return 0, false }
