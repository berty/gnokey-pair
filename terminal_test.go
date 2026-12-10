package main

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

func TestLineReaderPendingReadIsInherited(t *testing.T) {
	t.Parallel()
	pr, pw := io.Pipe()
	l := newLineReader(pr)
	first := l.Line()  // the idle wait starts the read
	second := l.Line() // a question asked later gets the same pending read
	if first != second {
		t.Fatal("two reads pending")
	}
	go pw.Write([]byte("y\n"))
	if s, err := l.Next(context.Background()); s != "y\n" || err != nil {
		t.Fatalf("got %q, %v", s, err)
	}
}

func TestLineReaderNoReadAfterLine(t *testing.T) {
	t.Parallel()
	pr, pw := io.Pipe()
	l := newLineReader(pr)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	go pw.Write([]byte("a\n"))
	if s, _ := l.Next(ctx); s != "a\n" {
		t.Fatalf("got %q", s)
	}
	// No read may be pending now: a stray reader would swallow "b".
	go pw.Write([]byte("b\nc\n"))
	time.Sleep(50 * time.Millisecond)
	if s, _ := l.Next(ctx); s != "b\n" {
		t.Fatalf("got %q", s)
	}
	if s, _ := l.Next(ctx); s != "c\n" {
		t.Fatalf("got %q", s)
	}
}

func TestLineReaderEOF(t *testing.T) {
	t.Parallel()
	l := newLineReader(strings.NewReader("last"))
	if s, err := l.Next(context.Background()); s != "last" || !errors.Is(err, io.EOF) {
		t.Fatalf("got %q, %v", s, err)
	}
	if s, err := l.Next(context.Background()); s != "" || !errors.Is(err, io.EOF) {
		t.Fatalf("after EOF: got %q, %v", s, err)
	}
}

func TestLineReaderCancelKeepsTheRead(t *testing.T) {
	t.Parallel()
	pr, pw := io.Pipe()
	l := newLineReader(pr)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := l.Next(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
	go pw.Write([]byte("kept\n"))
	if s, _ := l.Next(context.Background()); s != "kept\n" {
		t.Fatalf("got %q", s)
	}
}
