package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/berty/gnokey-pair/protocol"
)

func TestLookupKey(t *testing.T) {
	t.Parallel()
	keys := []keyInfo{
		{Name: "main", Type: "local", Address: "g1main"},
		{Name: "nano", Type: "ledger", Address: "g1nano"},
		{Name: "cold", Type: "offline", Address: "g1cold"},
	}
	if k, err := lookupKey(keys, "nano"); err != nil || k.Address != "g1nano" {
		t.Fatalf("by name: %+v %v", k, err)
	}
	if k, err := lookupKey(keys, "g1main"); err != nil || k.Name != "main" {
		t.Fatalf("by address: %+v %v", k, err)
	}
	if _, err := lookupKey(keys, "nope"); err == nil || err.Error() != `no key "nope"; keys that can sign: main, nano` {
		t.Fatalf("unknown: %v", err)
	}
	if _, err := lookupKey(keys, "cold"); err == nil || err.Error() != `"cold" (offline) cannot sign` {
		t.Fatalf("offline: %v", err)
	}
}

func TestShowIdentityPrintsTheQR(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ arg, typed string }{{"main", ""}, {"", "1\n"}} {
		pc := newPipelineCase()
		var out bytes.Buffer
		if err := pc.pairing(strings.NewReader(c.typed), &out).showIdentity(context.Background(), c.arg); err != nil {
			t.Fatalf("%q: %v", c.arg, err)
		}
		qr, err := renderQR(protocol.IdentityURI(signerAddr.String(), "main"))
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"Address  " + signerAddr.String(), "Key name main", qr} {
			if !strings.Contains(out.String(), want) {
				t.Fatalf("%q: no %q in:\n%s", c.arg, want, out.String())
			}
		}
	}
}

func TestShowIdentityCancelled(t *testing.T) {
	t.Parallel()
	pc := newPipelineCase()
	var out bytes.Buffer
	if err := pc.pairing(strings.NewReader("\n"), &out).showIdentity(context.Background(), ""); err != errCancelled {
		t.Fatalf("got %v", err)
	}
}
