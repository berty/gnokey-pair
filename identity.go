package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/berty/gnokey-pair/protocol"
)

// An identity request asks for the address and the name of a key the user
// picks here, so that the phone need not have them typed. Nothing is signed,
// and only the chosen key leaves the computer.

// signable says whether gnokey can sign with k: offline keys hold only a
// public key, and multisig keys sign through other keys.
func signable(k keyInfo) bool { return k.Type == "local" || k.Type == "ledger" }

// pickKey lists the keybase and has the user choose a key that can sign. An
// empty line cancels (errCancelled); anything else asks again.
func (p *pairing) pickKey(ctx context.Context, question string) (*keyInfo, error) {
	keys, err := p.keys.List(ctx)
	if err != nil {
		return nil, failf(protocol.CodeSignerUnavailable, "gnokey list: %v", err)
	}
	var offered []keyInfo
	for _, k := range keys {
		if signable(k) {
			offered = append(offered, k)
			p.printf("  %d. %s (%s) %s\n", len(offered), esc(k.Name), k.Type, k.Address)
		} else {
			p.printf("%s\n", p.st.note(fmt.Sprintf("     %s (%s) %s — cannot sign, not offered", esc(k.Name), k.Type, k.Address)))
		}
	}
	if len(offered) == 0 {
		return nil, failf(protocol.CodeSignerUnavailable, "no key that can sign in gnokey list")
	}
	for {
		p.printQuestion(question)
		s, err := p.in.Next(ctx)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		s = strings.TrimSpace(s)
		if s == "" || err != nil {
			return nil, errCancelled
		}
		if n, convErr := strconv.Atoi(s); convErr == nil && n >= 1 && n <= len(offered) {
			return &offered[n-1], nil
		}
	}
}

func (p *pairing) processIdentity(ctx context.Context, raw []byte, words string) (*protocol.Result, error) {
	var req protocol.Request
	if err := json.Unmarshal(raw, &req); err != nil || req.Kind != protocol.KindIdentity {
		return nil, failf(protocol.CodeInvalidRequest, "not an identity request")
	}
	requester := "none"
	if req.Requester != nil && req.Requester.Name != "" {
		requester = esc(req.Requester.Name)
	}
	p.printf("\n%s %s %s %s\n", p.st.head("The phone asks for an identity"), p.st.note("(claimed requester: "+requester+")."),
		p.st.prompt("Check words:"), p.st.match(words))
	key, err := p.pickKey(ctx, "Send which key to the phone? [number, or Enter to cancel] ")
	if err != nil {
		return nil, err
	}
	return &protocol.Result{
		Status:   protocol.StatusSuccess,
		Identity: &protocol.Identity{Address: key.Address, Name: key.Name},
	}, nil
}
