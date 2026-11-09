// Package egress 限制管理员配置的出站目标；DNS 解析在每次连接时重新校验，禁用重定向绕过。
package egress

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Policy struct{ TrustedHosts map[string]bool }

func (p Policy) Validate(raw string) error {
	u, e := url.Parse(raw)
	if e != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" || u.RawQuery != "" || u.Scheme != "https" {
		return errors.New("invalid egress URL")
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || host == "metadata.google.internal" {
		return errors.New("unsafe egress host")
	}
	if ip := net.ParseIP(host); ip != nil {
		return p.checkIP(host, ip)
	}
	return nil
}
func (p Policy) checkIP(host string, ip net.IP) error {
	if ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() {
		return errors.New("unsafe egress IP")
	}
	if ip.IsPrivate() && !p.TrustedHosts[strings.ToLower(host)] {
		return errors.New("private egress not trusted")
	}
	return nil
}
func (p Policy) Client(timeout time.Duration) *http.Client {
	d := net.Dialer{Timeout: 5 * time.Second}
	transport := &http.Transport{TLSHandshakeTimeout: 5 * time.Second, ResponseHeaderTimeout: timeout, MaxIdleConns: 32, MaxIdleConnsPerHost: 4, IdleConnTimeout: time.Minute, Proxy: nil}
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, e := net.SplitHostPort(address)
		if e != nil {
			return nil, e
		}
		ips, e := net.DefaultResolver.LookupIP(ctx, "ip", host)
		if e != nil {
			return nil, e
		}
		if len(ips) == 0 {
			return nil, errors.New("unresolved egress host")
		}
		for _, ip := range ips {
			if e = p.checkIP(host, ip); e != nil {
				return nil, e
			}
		}
		var last error
		for _, ip := range ips {
			conn, e := d.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
			if e == nil {
				return conn, nil
			}
			last = e
		}
		return nil, last
	}
	return &http.Client{Transport: transport, Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("egress redirects disabled") }}
}
