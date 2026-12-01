package main

import (
	"bytes"
	"context"
	"testing"
)

// A release says which version it is: the phone may ask to update it.
func TestVersionFlag(t *testing.T) {
	var out bytes.Buffer
	cmd := newCommand(&config{}, &out)
	if err := cmd.ParseAndRun(context.Background(), []string{"-version"}); err != nil {
		t.Fatal(err)
	}
	if got, want := out.String(), "gnokey-pair dev\n"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
