package main

import (
	"net"
	"strings"
	"testing"
)

func TestParsePublicURL(t *testing.T) {
	for in, want := range map[string]string{
		"":                             "",
		"https://avatars.example.com":  "https://avatars.example.com",
		"https://avatars.example.com/": "https://avatars.example.com",
		"http://192.168.1.20:3232":     "http://192.168.1.20:3232",
		"https://[2001:db8::1]:8443":   "https://[2001:db8::1]:8443",
	} {
		if got, err := parsePublicURL(in); err != nil || got != want {
			t.Errorf("parsePublicURL(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for in, says := range map[string]string{
		"avatars.example.com":             "full address",
		"ftp://avatars.example.com":       "full address",
		"https://":                        "full address",
		"https://:3232":                   "full address",
		"https://me:hunter2@example.com":  "leave out",
		"https://example.com/avatars":     "stop after the host",
		"https://example.com?x=1":         "stop after the host",
		"https://me:hunter2@exa mple.com": "-public-url",
	} {
		_, err := parsePublicURL(in)
		if err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("parsePublicURL(%q) = %v, want an error saying %q", in, err, says)
		} else if strings.Contains(err.Error(), "hunter2") {
			t.Errorf("the error repeats the password: %v", err)
		}
	}
}

func TestLocalAddress(t *testing.T) {
	for ip, want := range map[string]string{
		"0.0.0.0":      "http://127.0.0.1:3232",
		"::":           "http://127.0.0.1:3232",
		"127.0.0.1":    "http://127.0.0.1:3232",
		"192.168.1.20": "http://192.168.1.20:3232",
		"::1":          "http://[::1]:3232",
	} {
		if got := localAddress(&net.TCPAddr{IP: net.ParseIP(ip), Port: 3232}); got != want {
			t.Errorf("localAddress(%s) = %s, want %s", ip, got, want)
		}
	}
}
