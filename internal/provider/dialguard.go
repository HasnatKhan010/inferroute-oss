package provider

import (
	"context"
	"errors"
	"net"
	"time"
)

// ErrAddressDenied reports that a resolved upstream address is not safe to dial.
var ErrAddressDenied = errors.New("provider address denied by dial guard")

// Dialer creates guarded outbound provider connections.
type Dialer struct {
	base *net.Dialer
}

// NewDialer returns a dialer that checks the resolved IP address at dial time.
func NewDialer(timeout time.Duration) *Dialer {
	return &Dialer{base: &net.Dialer{Timeout: timeout, KeepAlive: 30 * time.Second}}
}

// DialContext implements http.Transport.DialContext.
func (d *Dialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	resolver := net.DefaultResolver
	ips, err := resolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	for _, ip := range ips {
		if denyIP(ip.IP) {
			return nil, ErrAddressDenied
		}
	}
	return d.base.DialContext(ctx, network, net.JoinHostPort(host, port))
}

func denyIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() || ip.IsMulticast() || ip.IsLinkLocalUnicast() {
		return true
	}
	if ip4 := ip.To4(); ip4 != nil {
		return ip4[0] == 169 && ip4[1] == 254
	}
	return ip.IsLinkLocalMulticast()
}
