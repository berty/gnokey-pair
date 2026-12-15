package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/berty/gnokey-pair/protocol"
	"github.com/berty/gnokey-pair/wormhole"
)

// run serves phones until ctx ends (Ctrl-C): it shows a code, serves the
// phone that joins it for as long as the channel lasts, then shows a new
// code. It fails only when gnokey or the relay cannot be reached.
func (p *pairing) run(ctx context.Context) error {
	v, err := p.keys.Version(ctx)
	if err != nil {
		return err
	}
	p.printf("%s\n", p.st.note(fmt.Sprintf("Signing with %s (gnokey %s)", p.cfg.gnokey, esc(v))))
	// data is announced only when this gnokey can sign a text
	ours := versions
	ours.Kinds = slices.Clone(versions.Kinds)
	if p.keys.CanSignData(ctx) {
		ours.Kinds = append(ours.Kinds, protocol.KindData)
	} else {
		p.printf("%s\n", p.st.note("note: this gnokey has no sign-data with -origin and -purpose, so the phone cannot ask it to sign a text"))
	}
	for {
		l, err := p.await(ctx, ours)
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			return err
		}
		p.converse(ctx, l)
		if ctx.Err() != nil {
			return nil
		}
	}
}

// await shows a code until a phone joins it. A code nobody used in time, or
// that a wrong guess burned, is replaced by a new one.
func (p *pairing) await(ctx context.Context, ours protocol.Versions) (link, error) {
	for {
		actx, cancel := context.WithTimeout(ctx, allocateTimeout)
		l, err := p.allocate(actx, ours)
		cancel()
		if err != nil {
			return nil, fmt.Errorf("relay %s: %w", p.cfg.relay, err)
		}
		qr, err := renderQR(protocol.PairingURI(l.Code(), p.cfg.relay))
		if err != nil {
			p.closeLink(ctx, l)
			return nil, err
		}
		p.printf("\n%s\n\n%s\n    %s\n\n%s\n",
			p.st.prompt("On your phone, choose \"Send to my computer\" or \"Get from my computer\" and scan this code, or type it:"),
			qr, p.st.match(l.Code()), p.st.note(fmt.Sprintf("Waiting for the phone (%s)...", p.cfg.timeout)))

		wctx, cancel := context.WithTimeout(ctx, p.cfg.timeout)
		err = p.handshake(wctx, l)
		expired := wctx.Err() != nil
		cancel()
		if err == nil {
			return l, nil
		}
		p.closeLink(ctx, l)
		switch {
		case ctx.Err() != nil:
			return nil, ctx.Err()
		case errors.Is(err, wormhole.ErrWrongCode):
			p.printf("%s\n", p.st.warn("Someone used a wrong code, so it is burned; here is a new one."))
		case expired:
			p.printf("%s\n", p.st.note("No phone came; here is a new code."))
		case errors.Is(err, wormhole.ErrMailboxLost), errors.Is(err, wormhole.ErrClosed), errors.Is(err, wormhole.ErrCrowded):
			// The relay pruned the mailbox (a laptop that slept), or
			// others took the code: a new code, as for a lost link.
			p.printf("%s\n", p.st.note("The relay lost this code; here is a new one."))
		default:
			return nil, err
		}
	}
}

// handshake waits for the phone to join l. Lines typed meanwhile are read and
// dropped: left in the terminal, an Enter pressed while waiting would end the
// link the moment the phone opened it.
func (p *pairing) handshake(ctx context.Context, l link) error {
	done := make(chan error, 1)
	go func() { done <- l.Handshake(ctx) }()
	terminal := p.in.Err() == nil
	for {
		var lines <-chan string
		if terminal {
			lines = p.in.Line()
		}
		select {
		case err := <-done:
			return err
		case <-lines:
			terminal = p.in.Err() == nil
		}
	}
}

// converse serves the joined phone until the channel ends: the phone's
// Close, a lost channel, an empty line on the terminal, or Ctrl-C.
func (p *pairing) converse(ctx context.Context, l link) {
	words := l.CheckWords()
	p.printf("%s %s %s %s\n", p.st.good("Connected to the phone."), p.st.prompt("Check words:"), p.st.match(words), p.st.note("(your phone shows the same)"))
	if !peerMulti(l.PeerVersions()) {
		p.serveOne(ctx, l, words)
		return
	}

	// One reader for the whole channel: the phone sends one request at a
	// time, so it waits on msgs while the request is served.
	rctx, stopReading := context.WithCancel(ctx)
	defer stopReading()
	msgs, lost := make(chan []byte), make(chan error, 1)
	go func() {
		for {
			b, err := l.Recv(rctx)
			if err != nil {
				lost <- err
				return
			}
			select {
			case msgs <- b:
			case <-rctx.Done():
				return
			}
		}
	}()

	terminal := true
	for {
		p.printf("%s\n", p.st.note(waitingLine))
		var lines <-chan string
		if terminal {
			lines = p.in.Line()
		}
		select {
		case <-ctx.Done():
			p.bye(ctx, l)
			return
		case s := <-lines:
			if p.in.Err() != nil { // no terminal: only the phone ends the channel
				terminal = false
				continue
			}
			if strings.TrimSpace(s) != "" {
				p.printf("%s\n", p.st.note("Press Enter alone to disconnect."))
				continue
			}
			p.printf("%s\n", p.st.note("Disconnected."))
			p.bye(ctx, l)
			return
		case <-lost:
			if ctx.Err() != nil {
				p.bye(ctx, l)
				return
			}
			p.printf("\n%s\n", p.st.warn("The channel to the phone is gone."))
			p.closeLink(ctx, l)
			return
		case b := <-msgs:
			if isClose(b) {
				p.printf("\n%s\n", p.st.note("The phone disconnected."))
				p.closeLink(ctx, l)
				return
			}
			res, _ := p.serve(ctx, b, words)
			if !p.answer(l, res) {
				p.closeLink(ctx, l)
				return
			}
			if ctx.Err() != nil {
				p.bye(ctx, l)
				return
			}
			p.finishByHand(ctx)
			p.printf("\n%s %s %s\n", p.st.good("Connected to the phone."), p.st.prompt("Check words:"), p.st.match(words))
		}
	}
}

const waitingLine = "Waiting for a request (Enter: disconnect and show a new code, Ctrl-C: quit)"

// serveOne serves a phone that sends one request per channel: it answers,
// waits for the phone to read the answer, and closes.
func (p *pairing) serveOne(ctx context.Context, l link, words string) {
	defer p.closeLink(ctx, l)
	wctx, cancel := context.WithTimeout(ctx, p.cfg.timeout)
	defer cancel()
	raw, err := l.Recv(wctx)
	if err != nil {
		p.printf("%s\n", p.st.bad("Waiting for the request: "+esc(err.Error())))
		return
	}
	res, _ := p.serve(ctx, raw, words)
	if !p.answer(l, res) {
		return
	}
	if ctx.Err() == nil {
		p.printf("%s\n", p.st.note(fmt.Sprintf("Waiting for the phone to read the answer (at most %s, Ctrl-C to quit)...", p.cfg.linger)))
		lctx, cancel := context.WithTimeout(ctx, p.cfg.linger)
		defer cancel()
		l.Recv(lctx) // received; nothing depends on it
	}
	p.finishByHand(ctx)
}

// answer sends res; false when the channel is gone.
func (p *pairing) answer(l link, res protocol.Result) bool {
	b, _ := json.Marshal(res)
	if err := l.Send(b); err != nil {
		p.printf("%s\n", p.st.bad("Answering the phone: "+esc(err.Error())))
		return false
	}
	return true
}

// finishByHand waits for the user's gnokey command, then removes the
// transaction file it needed (Signing by hand).
func (p *pairing) finishByHand(ctx context.Context) {
	if p.pending == "" {
		return
	}
	p.ask(ctx, "Press Enter once you have run the command; the transaction file is then removed. ")
	os.RemoveAll(p.pending)
	p.pending = ""
}

// bye tells the phone the channel ends, then leaves it.
func (p *pairing) bye(ctx context.Context, l link) {
	b, _ := json.Marshal(protocol.Close{Close: true})
	l.Send(b)
	p.closeLink(ctx, l)
}

// closeLink leaves the mailbox, within closeTimeout even after Ctrl-C.
func (p *pairing) closeLink(ctx context.Context, l link) {
	cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), closeTimeout)
	defer cancel()
	l.Close(cctx)
}
