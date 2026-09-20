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
	lookup func(context.Context, string) ([]net.IPAddr, error)
	dial   func(context.Context, string, string) (net.Conn, error)
}

// NewDialer returns a dialer that checks the resolved IP address at dial time.
func NewDialer(timeout time.Duration) *Dialer {
	base := &net.Dialer{Timeout: timeout, KeepAlive: 30 * time.Second}
	return &Dialer{
		lookup: net.DefaultResolver.LookupIPAddr,
		dial:   base.DialContext,
	}
}

// DialContext implements http.Transport.DialContext.
func (d *Dialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	ips, err := d.lookup(ctx, host)
	if err != nil {
		return nil, err
	}
	if len(ips) == 0 {
		return nil, &net.DNSError{Err: "no addresses", Name: host}
	}
	for _, ip := range ips {
		if denyIP(ip.IP) {
			return nil, ErrAddressDenied
		}
	}
	var dialErr error
	for _, ip := range ips {
		conn, candidateErr := d.dial(ctx, network, net.JoinHostPort(ip.IP.String(), port))
		if candidateErr == nil {
			return conn, nil
		}
		dialErr = candidateErr
	}
	return nil, dialErr
}

func denyIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() || ip.IsMulticast() || ip.IsLinkLocalUnicast() {
		return true
	}
	if ip4 := ip.To4(); ip4 != nil {
		linkLocal := ip4[0] == 169 && ip4[1] == 254
		carrierGradeNAT := ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127
		return linkLocal || carrierGradeNAT
	}
	return ip.IsLinkLocalMulticast()
}
