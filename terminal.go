package main

import (
	"bufio"
	"context"
	"io"
	"sync"
)

// lineReader reads the terminal one line at a time, with at most one read in
// flight. gnokey reads the password from the same terminal, so a read left
// pending while gnokey runs would steal it: a read starts only when someone
// waits for a line, and the next waiter inherits a read that is still
// pending (the idle wait's, when a request arrives first).
type lineReader struct {
	in *bufio.Reader

	mu      sync.Mutex
	pending chan string // nil when no read is in flight
	err     error       // sticky once the terminal is gone
}

func newLineReader(r io.Reader) *lineReader { return &lineReader{in: bufio.NewReader(r)} }

// Line returns the channel the pending read delivers on, starting one if
// none is in flight. Once the terminal is gone, it delivers "" at once.
func (l *lineReader) Line() <-chan string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.pending != nil {
		return l.pending
	}
	ch := make(chan string, 1)
	if l.err != nil {
		ch <- ""
		return ch
	}
	l.pending = ch
	go func() {
		s, err := l.in.ReadString('\n')
		l.mu.Lock()
		l.pending, l.err = nil, err
		l.mu.Unlock()
		ch <- s
	}()
	return ch
}

// Next waits for a line. The error is the terminal's (io.EOF), or ctx's, in
// which case the read stays pending for the next waiter.
func (l *lineReader) Next(ctx context.Context) (string, error) {
	select {
	case s := <-l.Line():
		return s, l.Err()
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

// Err is the terminal's error once a read hit it.
func (l *lineReader) Err() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.err
}
