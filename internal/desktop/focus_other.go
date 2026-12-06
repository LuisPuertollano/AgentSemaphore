//go:build !windows && !darwin && !linux

package desktop

func canFocus() bool { return false }

func focusSession(int, []string) (bool, string) { return false, "not supported here" }
