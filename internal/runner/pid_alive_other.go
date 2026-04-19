//go:build !darwin && !linux

package runner

func pidAlive(pid int) bool {
	return pid > 0
}
