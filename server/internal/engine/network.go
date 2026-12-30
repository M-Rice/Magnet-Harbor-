package engine

import (
	"fmt"
	"magnet-player/server/internal/magnet"
	"net"
)

type trackerSocket struct{ net.PacketConn }

func (s trackerSocket) WriteTo(p []byte, addr net.Addr) (int, error) {
	udp, ok := addr.(*net.UDPAddr)
	if !ok || !magnet.PublicIP(udp.IP) {
		return 0, fmt.Errorf("blocked tracker destination")
	}
	return s.PacketConn.WriteTo(p, addr)
}
func trackerListen(network, addr string) (net.PacketConn, error) {
	conn, e := net.ListenPacket(network, addr)
	if e != nil {
		return nil, e
	}
	return trackerSocket{conn}, nil
}
