package main

import (
	"bytes"
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/berty/gnokey-pair/protocol"
)

func identityRequest() []byte {
	return []byte(`{"kind":"identity","requester":{"name":"Gnokey Mobile"}}`)
}

func TestProcessIdentity(t *testing.T) {
	t.Parallel()
	main := keyInfo{Name: "main", Type: "local", Address: signerAddr.String(), PubKey: "gpub1main"}
	ledger := keyInfo{Name: "nano", Type: "ledger", Address: "g1ledgerledgerledgerledgerledgerledgerle", PubKey: "gpub1nano"}
	cold := keyInfo{Name: "cold", Type: "offline", Address: "g1coldcoldcoldcoldcoldcoldcoldcoldcoldco", PubKey: "gpub1cold"}
	for _, c := range []struct {
		name    string
		keys    []keyInfo
		listErr error
		typed   string
		want    protocol.Result
		asked   int // times the question is printed
	}{
		{"one key", []keyInfo{main}, nil, "1\n",
			protocol.Result{Status: "success", Identity: &protocol.Identity{Address: main.Address, Name: "main"}}, 1},
		{"re-asks", []keyInfo{main, cold, ledger}, nil, "x\n3\n2\n",
			protocol.Result{Status: "success", Identity: &protocol.Identity{Address: ledger.Address, Name: "nano"}}, 3},
		{"cancel", []keyInfo{main}, nil, "\n", protocol.Result{Status: "cancelled"}, 1},
		{"only offline", []keyInfo{cold}, nil, "1\n",
			protocol.Result{Status: "error", Code: "signer_unavailable", Detail: "no key that can sign in gnokey list"}, 0},
		{"empty keybase", nil, nil, "1\n",
			protocol.Result{Status: "error", Code: "signer_unavailable", Detail: "no key that can sign in gnokey list"}, 0},
		{"unreadable list", nil, errUnparsable, "1\n",
			protocol.Result{Status: "error", Code: "signer_unavailable", Detail: "gnokey list: unrecognized gnokey list output"}, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			pc := newPipelineCase()
			pc.keys.keys, pc.keys.listErr = c.keys, c.listErr
			var out bytes.Buffer
			res, _ := pc.pairing(strings.NewReader(c.typed), &out).serve(context.Background(), identityRequest(), "aardvark adroitness")
			if !identityResultEqual(res, c.want) {
				t.Fatalf("got %+v (identity %+v), want %+v\n%s", res, res.Identity, c.want, out.String())
			}
			if n := strings.Count(out.String(), "Send which key to the phone? [number, or Enter to cancel]"); n != c.asked {
				t.Fatalf("asked %d times, want %d:\n%s", n, c.asked, out.String())
			}
			if strings.Contains(out.String(), ". cold") {
				t.Fatalf("an offline key was offered:\n%s", out.String())
			}
			if c.asked > 0 && !strings.Contains(out.String(), "claimed requester: Gnokey Mobile") {
				t.Fatalf("no requester:\n%s", out.String())
			}
		})
	}
}

func identityResultEqual(a, b protocol.Result) bool {
	if (a.Identity == nil) != (b.Identity == nil) || a.Identity != nil && *a.Identity != *b.Identity {
		return false
	}
	a.Identity, b.Identity = nil, nil
	return reflect.DeepEqual(a, b)
}

func TestVersionsListIdentity(t *testing.T) {
	t.Parallel()
	if !slices.Contains(versions.Kinds, protocol.KindIdentity) {
		t.Fatal(versions.Kinds)
	}
}
