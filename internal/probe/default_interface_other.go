//go:build !darwin && !linux

package probe

import "net"

func detectPhysicalInterface() (*net.Interface, bool) {
	return nil, false
}
