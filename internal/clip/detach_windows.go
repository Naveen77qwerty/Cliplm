//go:build windows

package clip

import "syscall"

// Windows keeps clipboard data itself, so no holder is ever started.
func detachedAttr() *syscall.SysProcAttr { return nil }
