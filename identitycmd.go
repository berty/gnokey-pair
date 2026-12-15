package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/berty/gnokey-pair/protocol"
	"github.com/gnolang/gno/tm2/pkg/commands"
)

// `gnokey-pair identity` shows a key's address and name as a QR, for Gnokey
// Mobile's "Get from my computer" when the computer has no network: no relay,
// no node, nothing signed.

// newIdentityCommand reads the root's flags (-gnokey, -home), which the
// commands package also registers on each subcommand.
func newIdentityCommand(cfg *config, out io.Writer) *commands.Command {
	return commands.NewCommand(
		commands.Metadata{
			Name:       "identity",
			ShortUsage: "gnokey-pair identity [flags] [key name or address]",
			ShortHelp:  "show a key's address and name as a QR for the phone",
			LongHelp: "identity prints the address and the gnokey name of a key, and a QR of both, for\n" +
				"Gnokey Mobile's \"Get from my computer\". It needs no network. Without an\n" +
				"argument, it lists the keys that can sign and asks which one.",
		},
		commands.NewEmptyConfig(),
		func(ctx context.Context, args []string) error {
			if len(args) > 1 {
				return flag.ErrHelp
			}
			path, err := exec.LookPath(cfg.gnokey)
			if err != nil {
				return err
			}
			p := &pairing{
				cfg:  config{gnokey: path, home: cfg.home},
				in:   newLineReader(os.Stdin),
				out:  out,
				st:   styleFor(out),
				keys: &gnokeyBin{path: path, home: cfg.home, stdin: os.Stdin, stdout: out, stderr: os.Stderr},
			}
			var arg string
			if len(args) == 1 {
				arg = args[0]
			}
			err = p.showIdentity(ctx, arg)
			var f *failure
			switch {
			case errors.Is(err, errCancelled):
				return errors.New("cancelled")
			case errors.As(err, &f):
				return errors.New(f.detail)
			}
			return err
		},
	)
}

// lookupKey finds arg among keys, by name then by address.
func lookupKey(keys []keyInfo, arg string) (*keyInfo, error) {
	find := func(match func(keyInfo) bool) *keyInfo {
		for i := range keys {
			if match(keys[i]) {
				return &keys[i]
			}
		}
		return nil
	}
	k := find(func(k keyInfo) bool { return k.Name == arg })
	if k == nil {
		k = find(func(k keyInfo) bool { return k.Address == arg })
	}
	if k == nil {
		var names []string
		for _, k := range keys {
			if signable(k) {
				names = append(names, k.Name)
			}
		}
		return nil, fmt.Errorf("no key %q; keys that can sign: %s", arg, strings.Join(names, ", "))
	}
	if !signable(*k) {
		return nil, fmt.Errorf("%q (%s) cannot sign", k.Name, k.Type)
	}
	return k, nil
}

// showIdentity prints the key named or addressed by arg, or the one the user
// picks when arg is empty, with the QR of its IdentityURI.
func (p *pairing) showIdentity(ctx context.Context, arg string) error {
	var key *keyInfo
	if arg == "" {
		k, err := p.pickKey(ctx, "Show which key? [number, or Enter to cancel] ")
		if err != nil {
			return err
		}
		key = k
	} else {
		keys, err := p.keys.List(ctx)
		if err != nil {
			return fmt.Errorf("gnokey list: %w", err)
		}
		if key, err = lookupKey(keys, arg); err != nil {
			return err
		}
	}
	qr, err := renderQR(protocol.IdentityURI(key.Address, key.Name))
	if err != nil {
		return err
	}
	p.printf("\nAddress  %s\nKey name %s\n\n%s\n\n%s\n", p.st.strong(key.Address), p.st.strong(esc(key.Name)),
		p.st.prompt("In Gnokey Mobile, choose \"Get from my computer\" and scan this code:"), qr)
	return nil
}
