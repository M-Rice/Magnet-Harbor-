package magnet

import (
	"context"
	"fmt"
	"net"
)

// PublicDial verifies all resolved addresses and dials a vetted IP directly.
func PublicDial(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, e := net.SplitHostPort(addr)
	if e != nil {
		return nil, e
	}
	ips, e := net.DefaultResolver.LookupIPAddr(ctx, host)
	if e != nil {
		return nil, e
	}
	for _, ip := range ips {
		if !PublicIP(ip.IP) {
			return nil, fmt.Errorf("blocked private destination")
		}
	}
	var last error
	for _, ip := range ips {
		var d net.Dialer
		conn, e := d.DialContext(ctx, network, net.JoinHostPort(ip.IP.String(), port))
		if e == nil {
			return conn, nil
		}
		last = e
	}
	if last == nil {
		last = fmt.Errorf("no public address")
	}
	return nil, last
}
