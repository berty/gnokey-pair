package protocol

import (
	"strings"
	"testing"
)

func TestPairingURI(t *testing.T) {
	t.Parallel()
	uri := PairingURI("7-guitarist-revenge", DefaultRelay)
	if want := "gnopair:7-guitarist-revenge?relay=wss%3A%2F%2Fgnokey-pair.berty.io%2Fv1"; uri != want {
		t.Fatalf("got %s, want %s", uri, want)
	}
	code, relay, err := ParsePairingURI(uri)
	if err != nil || code != "7-guitarist-revenge" || relay != DefaultRelay {
		t.Fatalf("got %q %q %v", code, relay, err)
	}

	if code, relay, err := ParsePairingURI("gnopair:12-a-b"); err != nil || code != "12-a-b" || relay != "" {
		t.Fatalf("no relay: got %q %q %v", code, relay, err)
	}
	for _, bad := range []string{
		"7-guitarist-revenge",
		"gnopair:",
		"gnopair:?relay=wss%3A%2F%2Fx",
		"gnopair:7-a-b?relay=https%3A%2F%2Fx",
		"gnopair:7-a-b?relay=wss%3A",
		"gnopair:7-a-b?relay=%zz",
	} {
		if _, _, err := ParsePairingURI(bad); err == nil {
			t.Errorf("%q: no error", bad)
		}
	}
}

func TestIdentityURIRoundTrip(t *testing.T) {
	t.Parallel()
	uri := IdentityURI("g1abc", "my key;x")
	if want := "gnopair:identity/g1abc?name=my+key%3Bx"; uri != want {
		t.Fatalf("got %s, want %s", uri, want)
	}
	addr, name, err := ParseIdentityURI(uri)
	if err != nil || addr != "g1abc" || name != "my key;x" {
		t.Fatalf("got %q %q %v", addr, name, err)
	}
	if !IsIdentityURI(uri) || IsIdentityURI(PairingURI("7-a-b", DefaultRelay)) {
		t.Fatal("IsIdentityURI")
	}
}

func TestParseIdentityURIErrors(t *testing.T) {
	t.Parallel()
	for _, bad := range []string{
		"gnopair:7-a-b",
		"gnopair:identity/?name=x",
		"gnopair:identity/g1abc",
		"gnopair:identity/g1abc?name=",
		"gnopair:identity/g1abc?name=%zz",
		"identity/g1abc?name=k",
	} {
		if _, _, err := ParseIdentityURI(bad); err == nil {
			t.Errorf("%q: no error", bad)
		}
	}
}

func TestParsePairingURIRefusesIdentity(t *testing.T) {
	t.Parallel()
	_, _, err := ParsePairingURI(IdentityURI("g1abc", "k"))
	if err == nil || !strings.Contains(err.Error(), "identity QR") {
		t.Fatalf("got %v", err)
	}
}
