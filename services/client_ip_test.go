package services

import (
	"net/http/httptest"
	"testing"
)

func TestClientIPResolverUsesRemoteAddrWhenNoProxyIsTrusted(t *testing.T) {
	resolver, err := NewClientIPResolver("")
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest("GET", "/", nil)
	request.RemoteAddr = "10.0.0.8:1234"
	request.Header.Set("X-Real-IP", "203.0.113.20")
	request.Header.Set("X-Forwarded-For", "198.51.100.14")

	clientIP := resolver.ClientIP(request)
	if clientIP.String() != "10.0.0.8" {
		t.Errorf("ClientIP = %s, want RemoteAddr 10.0.0.8", clientIP)
	}
}

func TestClientIPResolverUsesXRealIPOnlyFromTrustedProxy(t *testing.T) {
	resolver, err := NewClientIPResolver("127.0.0.1/32")
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest("GET", "/", nil)
	request.RemoteAddr = "127.0.0.1:8080"
	request.Header.Set("X-Real-IP", "203.0.113.20")
	request.Header.Set("X-Forwarded-For", "198.51.100.14")

	clientIP := resolver.ClientIP(request)
	if clientIP.String() != "203.0.113.20" {
		t.Errorf("ClientIP = %s, want trusted X-Real-IP 203.0.113.20", clientIP)
	}
}

func TestClientIPResolverIgnoresXRealIPFromUntrustedPeer(t *testing.T) {
	resolver, err := NewClientIPResolver("127.0.0.1/32")
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest("GET", "/", nil)
	request.RemoteAddr = "10.0.0.8:1234"
	request.Header.Set("X-Real-IP", "203.0.113.20")

	clientIP := resolver.ClientIP(request)
	if clientIP.String() != "10.0.0.8" {
		t.Errorf("ClientIP = %s, want untrusted RemoteAddr 10.0.0.8", clientIP)
	}
}

func TestNewClientIPResolverRejectsInvalidCIDR(t *testing.T) {
	if _, err := NewClientIPResolver("not-a-cidr"); err == nil {
		t.Fatal("NewClientIPResolver accepted an invalid CIDR")
	}
}
