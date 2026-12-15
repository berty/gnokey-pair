// gnokey-pair receives a transaction from a phone over an end-to-end
// encrypted magic-wormhole channel, shows its own review, and has the
// unmodified gnokey binary sign it. See docs/design.md.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	"github.com/berty/gnokey-pair/protocol"
	"github.com/gnolang/gno/tm2/pkg/commands"
)

// version is set at release time (-ldflags "-X main.version=…").
var version = "dev"

func main() {
	cmd := newCommand(&config{}, os.Stdout)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	// A second Ctrl-C quits at once.
	go func() {
		<-ctx.Done()
		stop()
	}()
	cmd.Execute(ctx, os.Args[1:])
}

func newCommand(cfg *config, out io.Writer) *commands.Command {
	cmd := commands.NewCommand(
		commands.Metadata{
			Name:       "gnokey-pair",
			ShortUsage: "gnokey-pair [flags] | gnokey-pair identity [flags] [key]",
			ShortHelp:  "sign on this computer a transaction sent from your phone",
			LongHelp: "gnokey-pair shows a code and a QR for Gnokey Mobile's \"Send to my computer\".\n" +
				"Over an end-to-end encrypted channel it receives the phone's requests, one at a\n" +
				"time, until either side ends the channel: it reviews each, signs it with gnokey,\n" +
				"and broadcasts it or returns it to the phone. Ctrl-C quits.\n" +
				"gnokey-pair identity shows a key's address and name as a QR, with no network.",
		},
		cfg,
		func(ctx context.Context, args []string) error {
			if len(args) != 0 {
				return flag.ErrHelp
			}
			if cfg.version {
				_, err := fmt.Fprintln(out, "gnokey-pair", version)
				return err
			}
			return execPair(ctx, *cfg)
		},
	)
	cmd.AddSubCommands(newIdentityCommand(cfg, out))
	return cmd
}

func (c *config) RegisterFlags(fs *flag.FlagSet) {
	fs.StringVar(&c.remote, "remote", "", "node for the request's chain (default: ask before using the one the phone suggests)")
	fs.StringVar(&c.relay, "relay", protocol.DefaultRelay, "mailbox server")
	fs.StringVar(&c.gnokey, "gnokey", "gnokey", "gnokey binary, looked up in $PATH")
	fs.StringVar(&c.home, "home", "", "passed to gnokey as -home")
	fs.DurationVar(&c.timeout, "timeout", 10*time.Minute, "how long to wait for the phone")
	fs.DurationVar(&c.linger, "linger", 10*time.Minute, "after answering, how long to wait for the phone to read the answer")
	fs.BoolVar(&c.manual, "manual", false, "print the gnokey command instead of running gnokey")
	fs.BoolVar(&c.version, "version", false, "print the version and exit")
}

func execPair(ctx context.Context, cfg config) error {
	path, err := exec.LookPath(cfg.gnokey)
	if err != nil {
		return err
	}
	cfg.gnokey = path
	p := &pairing{
		cfg:      cfg,
		allocate: allocateWormhole(cfg.relay),
		in:       newLineReader(os.Stdin),
		out:      os.Stdout,
		st:       styleFor(os.Stdout),
		keys:     &gnokeyBin{path: path, home: cfg.home, stdin: os.Stdin, stdout: os.Stdout, stderr: os.Stderr},
		dial:     dialNode,
		now:      time.Now,
	}
	return p.run(ctx)
}
