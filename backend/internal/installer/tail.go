package installer

import (
	"bytes"
	"encoding/json/v2"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// tail keeps the last lines of what building an app writes, for the person who waits.
type tail struct {
	heard time.Time
	rest  []byte
	lines []string
	mu    sync.Mutex
}

const (
	tailLines   = 200
	longestLine = 400
)

var terminalCodes = regexp.MustCompile(`\x1b\[[0-9;?]*[\x20-\x2f]*[\x40-\x7e]|\x1b[\x40-\x5f]|[\x00-\x08\x0b-\x1f\x7f]`)

func (t *tail) Write(written []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.heard = time.Now()
	t.rest = append(t.rest, written...)
	for {
		index := bytes.IndexByte(t.rest, '\n')
		if index < 0 {
			break
		}
		t.add(t.rest[:index])
		t.rest = t.rest[index+1:]
	}
	return len(written), nil
}

// add reads one line of progress, which is a message in JSON or plain text; the caller holds the lock.
func (t *tail) add(line []byte) {
	var message struct {
		Log    string `json:"log"`
		Status string `json:"status"`
		Error  string `json:"error"`
	}
	text := string(line)
	if json.Unmarshal(line, &message) == nil {
		text = message.Log + message.Status + message.Error
	}
	for part := range strings.Lines(terminalCodes.ReplaceAllString(text, "")) {
		part = strings.TrimRight(part, "\r\n ")
		if part == "" || !utf8.ValidString(part) {
			continue
		}
		if len(part) > longestLine {
			part = strings.ToValidUTF8(part[:longestLine], "") + "…"
		}
		t.lines = append(t.lines, part)
	}
	if extra := len(t.lines) - tailLines; extra > 0 {
		t.lines = append(t.lines[:0], t.lines[extra:]...)
	}
}

// last gives the last line written, and for how long nothing followed it.
func (t *tail) last() (string, time.Duration) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.lines) == 0 {
		return "", 0
	}
	return t.lines[len(t.lines)-1], time.Since(t.heard)
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.Join(t.lines, "\n")
}
