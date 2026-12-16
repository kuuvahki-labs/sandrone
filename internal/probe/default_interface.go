package probe

import (
	"net"

	"github.com/sagernet/sing/common/control"
	M "github.com/sagernet/sing/common/metadata"
)

func physicalInterfaceDialer() Dialer {
	iface, ok := detectPhysicalInterface()
	if !ok || iface == nil {
		return &net.Dialer{}
	}
	finder := control.NewDefaultInterfaceFinder()
	_ = finder.Update()
	return &net.Dialer{
		Control: control.BindToInterfaceFunc(finder, func(_ string, address string) (string, int, error) {
			remoteAddr := M.ParseSocksaddr(address).Addr
			if remoteAddr.IsValid() {
				if localIface, findErr := finder.ByAddr(remoteAddr); findErr == nil {
					return localIface.Name, localIface.Index, nil
				}
			}
			return iface.Name, iface.Index, nil
		}),
	}
}
