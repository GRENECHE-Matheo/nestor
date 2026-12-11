package lanscan

import (
	"context"
	"net"
	"strconv"
	"sync"
	"time"
)

const (
	// probeTimeout bounds each knock on a device's door: on a home network an answer comes in a few milliseconds.
	probeTimeout = 600 * time.Millisecond
	// probeParallel bounds the knocks at once.
	probeParallel = 64
)

// probe asks each device, by opening and closing a connection, which of the services of portRules it answers on.
// Nothing is sent over the connections.
func probe(ctx context.Context, ips []string) map[string]map[int]bool {
	open := map[string]map[int]bool{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	limit := make(chan struct{}, probeParallel)
	dialer := net.Dialer{Timeout: probeTimeout}
	for _, ip := range ips {
		for _, rule := range portRules {
			wg.Go(func() {
				limit <- struct{}{}
				defer func() { <-limit }()
				conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(ip, strconv.Itoa(rule.port)))
				if err != nil {
					return
				}
				_ = conn.Close()
				mu.Lock()
				defer mu.Unlock()
				if open[ip] == nil {
					open[ip] = map[int]bool{}
				}
				open[ip][rule.port] = true
			})
		}
	}
	wg.Wait()
	return open
}
