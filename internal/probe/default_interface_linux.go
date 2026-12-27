//go:build linux

package probe

import (
	"bufio"
	"net"
	"os"
	"strconv"
	"strings"
)

func detectPhysicalInterface() (*net.Interface, bool) {
	file, err := os.Open("/proc/net/route")
	if err != nil {
		return nil, false
	}
	defer func() { _ = file.Close() }()

	scanner := bufio.NewScanner(file)
	if !scanner.Scan() {
		return nil, false
	}
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 8 {
			continue
		}
		// Destination == 0.0.0.0 and Mask == 0.0.0.0 with RTF_UP|RTF_GATEWAY (0x3).
		if fields[1] != "00000000" || fields[7] != "00000000" {
			continue
		}
		flags, err := strconv.ParseUint(fields[3], 16, 32)
		if err != nil || flags&0x3 != 0x3 {
			continue
		}
		iface, err := net.InterfaceByName(fields[0])
		if err != nil {
			continue
		}
		return iface, true
	}
	if err := scanner.Err(); err != nil {
		return nil, false
	}
	return nil, false
}
