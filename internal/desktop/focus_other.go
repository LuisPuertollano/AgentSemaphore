//go:build !windows && !darwin && !linux

package desktop

func canFocus() bool { return false }

func focusSession(int) bool { return false }
