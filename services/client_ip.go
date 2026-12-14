package services

import (
	"fmt"
	"net"
	"net/http"
	"strings"
)

type ClientIPResolver struct {
	trustedProxies []*net.IPNet
}

func NewClientIPResolver(trustedProxyCIDRs string) (*ClientIPResolver, error) {
	resolver := &ClientIPResolver{}
	for _, value := range strings.Split(trustedProxyCIDRs, ",") {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		_, network, err := net.ParseCIDR(value)
		if err != nil {
			return nil, fmt.Errorf("parse trusted proxy CIDR %q: %w", value, err)
		}
		resolver.trustedProxies = append(resolver.trustedProxies, network)
	}
	return resolver, nil
}

func (r *ClientIPResolver) ClientIP(request *http.Request) net.IP {
	remoteIP := parseRemoteIP(request.RemoteAddr)
	if remoteIP == nil {
		return nil
	}
	for _, network := range r.trustedProxies {
		if network.Contains(remoteIP) {
			if forwardedIP := net.ParseIP(strings.TrimSpace(request.Header.Get("X-Real-IP"))); forwardedIP != nil {
				return forwardedIP
			}
			break
		}
	}
	return remoteIP
}

func parseRemoteIP(address string) net.IP {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		host = strings.Trim(address, "[]")
	}
	return net.ParseIP(host)
}
