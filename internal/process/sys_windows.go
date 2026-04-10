//go:build windows

package process

import (
	"os"
	"syscall"
)

func defaultSysProcAttr() *syscall.SysProcAttr {
	// Job Objects are the target for production-grade process tree management.
	// M1 keeps a simple process-group compatible setup.
	return &syscall.SysProcAttr{
		CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP,
	}
}

func killTree(pid int, force bool) error {
	proc, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	if force {
		return proc.Kill()
	}
	return proc.Signal(os.Interrupt)
}
