//go:build darwin || linux

package hostguard

import "os"

func currentIsPrivileged() bool {
	return os.Geteuid() == 0
}
