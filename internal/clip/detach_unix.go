//go:build !windows

package clip

import "syscall"

// detachedAttr starts the holder in its own session so it survives its parent.
func detachedAttr() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setsid: true} }
