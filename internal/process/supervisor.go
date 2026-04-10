package process

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"time"
)

type Child struct {
	Cmd    *exec.Cmd
	Stdin  io.WriteCloser
	Stdout io.ReadCloser
}

func Start(command string, args []string) (*Child, error) {
	if command == "" {
		return nil, errors.New("empty command")
	}
	cmd := exec.Command(command, args...)
	cmd.SysProcAttr = defaultSysProcAttr()

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("create stdin pipe: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("create stdout pipe: %w", err)
	}
	cmd.Stderr = os.Stderr

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start command: %w", err)
	}

	return &Child{
		Cmd:    cmd,
		Stdin:  stdin,
		Stdout: stdout,
	}, nil
}

func Wait(child *Child) error {
	if child == nil || child.Cmd == nil {
		return nil
	}
	return child.Cmd.Wait()
}

func Terminate(child *Child, timeout time.Duration) error {
	if child == nil || child.Cmd == nil || child.Cmd.Process == nil {
		return nil
	}
	if err := killTree(child.Cmd.Process.Pid, false); err != nil {
		return err
	}

	done := make(chan error, 1)
	go func() {
		done <- child.Cmd.Wait()
	}()

	select {
	case err := <-done:
		return err
	case <-time.After(timeout):
		return killTree(child.Cmd.Process.Pid, true)
	}
}
