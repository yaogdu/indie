//go:build !darwin && !linux

package hostguard

func currentIsPrivileged() bool {
	return false
}
