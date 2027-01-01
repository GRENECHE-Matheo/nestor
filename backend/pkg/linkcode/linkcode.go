// Package linkcode makes short one-time codes, shown by Nestor and given by another device to prove it may be linked.
package linkcode

import (
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"
	"sync"
	"time"

	kit "kit.getarcane.app"
)

type (
	pending[T any] struct {
		expiresAt time.Time
		value     T
	}

	// Codes holds the codes not used yet, in memory only: their hash, never the code. Each carries a value, given back
	// to whoever brings the code. The zero value is ready to use.
	Codes[T any] struct {
		codes        map[string]pending[T]
		failuresByIP map[string][]time.Time
		failuresAll  []time.Time
		mu           sync.Mutex
	}
)

const (
	// TTL is how long a code works.
	TTL = 10 * time.Minute
	// Length is the number of characters of a code.
	Length = 8
	// MaxFailures bounds wrong codes per minute per caller; the global cap prevents distributed floods without letting
	// one address lock out the others.
	MaxFailures       = 20
	maxGlobalFailures = 100
	maxCodes          = 5
	// alphabet leaves out letters and digits easy to mix up.
	alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
)

var (
	ErrInvalid         = errors.New("this code is wrong or expired")
	ErrTooManyFailures = errors.New("too many wrong codes: wait a minute")
)

// New makes a code that carries a value. The oldest code goes when there are too many.
func (c *Codes[T]) New(value T) (string, time.Time, error) {
	code := make([]byte, Length)
	if _, err := rand.Read(code); err != nil {
		return "", time.Time{}, fmt.Errorf("make a code: %w", err)
	}
	for i, b := range code {
		code[i] = alphabet[int(b)%len(alphabet)]
	}
	now := time.Now()
	expiresAt := now.Add(TTL)

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.codes == nil {
		c.codes = map[string]pending[T]{}
	}
	for hash, waiting := range c.codes {
		if now.After(waiting.expiresAt) {
			delete(c.codes, hash)
		}
	}
	for len(c.codes) >= maxCodes {
		oldest, oldestExpiry := "", time.Time{}
		for hash, waiting := range c.codes {
			if oldest == "" || waiting.expiresAt.Before(oldestExpiry) {
				oldest, oldestExpiry = hash, waiting.expiresAt
			}
		}
		delete(c.codes, oldest)
	}
	c.codes[kit.SHA256Hex(string(code))] = pending[T]{expiresAt: expiresAt, value: value}
	return string(code), expiresAt, nil
}

// Use checks a code, spends it and returns its value. Spaces, dashes and case do not matter. Wrong codes are counted
// per caller address, plus a higher global cap.
func (c *Codes[T]) Use(caller, code string) (T, error) {
	var none T
	// Each connection comes from another port: only the address tells who it is.
	clientIP := caller
	if host, _, err := net.SplitHostPort(caller); err == nil {
		clientIP = host
	}
	now := time.Now()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.failuresByIP == nil {
		c.failuresByIP = map[string][]time.Time{}
	}
	prune := func(at time.Time) bool { return now.Sub(at) > time.Minute }
	c.failuresAll = slices.DeleteFunc(c.failuresAll, prune)
	for ip, failures := range c.failuresByIP {
		if recent := slices.DeleteFunc(failures, prune); len(recent) > 0 {
			c.failuresByIP[ip] = recent
		} else {
			delete(c.failuresByIP, ip)
		}
	}
	if len(c.failuresByIP[clientIP]) >= MaxFailures || len(c.failuresAll) >= maxGlobalFailures {
		return none, ErrTooManyFailures
	}
	hash := kit.SHA256Hex(strings.ToUpper(strings.NewReplacer(" ", "", "-", "").Replace(code)))
	waiting, found := c.codes[hash]
	if !found || now.After(waiting.expiresAt) {
		c.failuresByIP[clientIP] = append(c.failuresByIP[clientIP], now)
		c.failuresAll = append(c.failuresAll, now)
		return none, ErrInvalid
	}
	delete(c.codes, hash)
	return waiting.value, nil
}
