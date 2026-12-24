package main

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
)

// parsePublicURL checks -public-url: a scheme and a host, no more. The
// overlay's pages load from the root, so a path would only half work.
func parsePublicURL(s string) (string, error) {
	if s == "" {
		return "", nil
	}
	u, err := url.Parse(s)
	if err != nil {
		var ue *url.Error // its text repeats the address, and any password in it
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return "", fmt.Errorf("-public-url: %w", err)
	}
	switch {
	case u.Scheme != "http" && u.Scheme != "https", u.Hostname() == "":
		return "", fmt.Errorf("-public-url %q: use a full address, like https://avatars.example.com", s)
	case u.User != nil:
		return "", fmt.Errorf("-public-url: leave out the name and password")
	case u.Path != "" && u.Path != "/", u.RawQuery != "", u.Fragment != "":
		return "", fmt.Errorf("-public-url %q: stop after the host; the overlay needs the root of its address", s)
	}
	return u.Scheme + "://" + u.Host, nil
}

// localAddress is where this machine reaches a listener. One on every
// interface is on loopback too, and 0.0.0.0 isn't an address to open.
func localAddress(a net.Addr) string {
	if t, ok := a.(*net.TCPAddr); ok && t.IP.IsUnspecified() {
		return "http://" + net.JoinHostPort("127.0.0.1", strconv.Itoa(t.Port))
	}
	return "http://" + a.String()
}
