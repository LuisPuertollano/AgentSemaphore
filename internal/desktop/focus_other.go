//go:build !windows

package desktop

const canFocus = false

func focusSession(int) bool { return false }
