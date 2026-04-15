package hostguard

import "runtime"

func currentGOOS() string {
	return runtime.GOOS
}
