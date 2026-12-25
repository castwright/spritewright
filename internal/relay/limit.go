package relay

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

// limiter lets each key do burst things at once and then one every refill.
type limiter struct {
	burst  float64
	refill time.Duration

	mu   sync.Mutex
	left map[string]bucket
}

type bucket struct {
	tokens float64
	at     time.Time
}

const maxBuckets = 50_000

func newLimiter(burst int, refill time.Duration) *limiter {
	return &limiter{burst: float64(burst), refill: refill, left: map[string]bucket{}}
}

func (l *limiter) allow(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	b, ok := l.left[key]
	if !ok {
		if len(l.left) >= maxBuckets {
			l.sweep(now)
		}
		b = bucket{tokens: l.burst, at: now}
	}
	b.tokens = min(l.burst, b.tokens+float64(now.Sub(b.at))/float64(l.refill))
	b.at = now
	ok = b.tokens >= 1
	if ok {
		b.tokens--
	}
	l.left[key] = b
	return ok
}

// sweep forgets keys that are back to full. If that's none of them, it's an
// attack, and forgetting everyone beats running out of memory.
func (l *limiter) sweep(now time.Time) {
	full := time.Duration(l.burst) * l.refill
	for k, b := range l.left {
		if now.Sub(b.at) >= full {
			delete(l.left, k)
		}
	}
	if len(l.left) >= maxBuckets {
		clear(l.left)
	}
}

// client is the address a request came from; a whole /64 on IPv6, which is one
// customer's.
func (s *Server) client(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if s.cfg.TrustForwarded {
		// The last one is what our own proxy saw. Anything before it is whatever
		// the client claimed.
		all := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
		if last := strings.TrimSpace(all[len(all)-1]); last != "" {
			host = last
		}
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return host
	}
	if ip = ip.Unmap(); ip.Is6() {
		if p, err := ip.Prefix(64); err == nil {
			return p.String()
		}
	}
	return ip.String()
}

// block is the /48 a client's address is in, or the address itself on IPv4.
func block(client string) string {
	if p, err := netip.ParsePrefix(client); err == nil {
		if wide, err := p.Addr().Prefix(48); err == nil {
			return wide.String()
		}
	}
	return client
}
