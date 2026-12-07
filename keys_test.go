package main

import "testing"

func TestParseList(t *testing.T) {
	t.Parallel()
	keys, err := parseList("0. a (ledger) - addr: g1x pub: gpub1y, path: 44'/118'/0'/0/0\n\n1. b c (local) - addr: g1z pub: gpub1w, path: <nil>\n")
	if err != nil || len(keys) != 2 || keys[0].Type != "ledger" || keys[1].Name != "b c" {
		t.Fatalf("%+v, %v", keys, err)
	}
	if _, err := parseList("Key: a\n"); err == nil {
		t.Fatal("unrecognized output parsed")
	}
}

// Only a sign-data that binds the proof to an origin and a purpose counts: an
// older one signs documents a verifier now refuses.
func TestSignDataUsage(t *testing.T) {
	t.Parallel()
	for help, want := range map[string]bool{
		"USAGE\n  sign-data [flags] <key-name or address>\n\nFLAGS\n  -chainid ...\n  -origin ...\n  -purpose ...\n": true,
		"USAGE\n  sign-data [flags] <key-name or address>\n\nFLAGS\n  -chainid ...\n  -data-path ...\n":              false,
		"flag provided but not defined: -h\n": false,
	} {
		if got := signDataUsage(help); got != want {
			t.Errorf("%q: got %v", help, got)
		}
	}
}
