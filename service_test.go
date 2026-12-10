package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/berty/gnokey-pair/protocol"
	"github.com/berty/gnokey-pair/wormhole"
)

// fakeLink is the desktop's end of a channel, played in memory; the test is
// the phone.
type fakeLink struct {
	code      string
	handshake func(ctx context.Context) error
	peer      protocol.Versions

	toDesk  chan []byte
	toPhone chan []byte
	recvErr chan error

	closeOnce sync.Once
	closed    chan struct{}
}

func newFakeLink(code string, peer protocol.Versions) *fakeLink {
	return &fakeLink{
		code: code, peer: peer,
		handshake: func(context.Context) error { return nil },
		toDesk:    make(chan []byte, 16),
		toPhone:   make(chan []byte, 16),
		recvErr:   make(chan error, 1),
		closed:    make(chan struct{}),
	}
}

func (l *fakeLink) Code() string                        { return l.code }
func (l *fakeLink) Handshake(ctx context.Context) error { return l.handshake(ctx) }
func (l *fakeLink) CheckWords() string                  { return "aardvark adroitness" }
func (l *fakeLink) PeerVersions() json.RawMessage {
	b, _ := json.Marshal(protocol.AppVersions(l.peer))
	return b
}
func (l *fakeLink) Send(b []byte) error {
	select {
	case <-l.closed:
		return wormhole.ErrClosed
	default:
	}
	l.toPhone <- b
	return nil
}
func (l *fakeLink) Recv(ctx context.Context) ([]byte, error) {
	select {
	case b := <-l.toDesk:
		return b, nil
	case err := <-l.recvErr:
		return nil, err
	case <-l.closed:
		return nil, wormhole.ErrClosed
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
func (l *fakeLink) Close(context.Context) error {
	l.closeOnce.Do(func() { close(l.closed) })
	return nil
}

var (
	multiPhone = protocol.Versions{V: 1, Kinds: []string{protocol.KindTx, protocol.KindData, protocol.KindIdentity}, Features: []string{protocol.FeatureMulti}}
	oldPhone   = protocol.Versions{V: 1, Kinds: []string{protocol.KindTx, protocol.KindData}}
)

// serviceCase runs the service against fake links: links[i] answers the
// i-th allocation; past them, a link waits for a phone that never comes.
type serviceCase struct {
	t      *testing.T
	pc     *pipelineCase
	links  []*fakeLink
	term   *io.PipeWriter
	out    *lockedBuffer
	cancel context.CancelFunc
	done   chan error

	mu     sync.Mutex
	allocs int
}

func startService(t *testing.T, timeout time.Duration, links ...*fakeLink) *serviceCase {
	t.Helper()
	pr, pw := io.Pipe()
	c := &serviceCase{t: t, pc: newPipelineCase(), links: links, term: pw, out: &lockedBuffer{}, done: make(chan error, 1)}
	p := c.pc.pairing(pr, c.out)
	p.cfg.timeout, p.cfg.linger = timeout, time.Second
	p.allocate = func(context.Context, protocol.Versions) (link, error) {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.allocs++
		if c.allocs <= len(c.links) {
			return c.links[c.allocs-1], nil
		}
		l := newFakeLink("9-never-came", multiPhone)
		l.handshake = func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }
		return l, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	go func() { c.done <- p.run(ctx) }()
	t.Cleanup(func() {
		cancel()
		pw.Close()
		select {
		case <-c.done:
		case <-time.After(5 * time.Second):
			t.Error("the service did not stop")
		}
	})
	return c
}

func (c *serviceCase) allocations() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.allocs
}

// waitOut waits until the output holds s n times.
func (c *serviceCase) waitOut(s string, n int) {
	c.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for strings.Count(c.out.String(), s) < n {
		if time.Now().After(deadline) {
			c.t.Fatalf("waiting for %d× %q in:\n%s", n, s, c.out.String())
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func (c *serviceCase) waitAllocs(n int) {
	c.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for c.allocations() < n {
		if time.Now().After(deadline) {
			c.t.Fatalf("%d allocations, want %d:\n%s", c.allocations(), n, c.out.String())
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func (c *serviceCase) typeLine(s string) {
	go c.term.Write([]byte(s))
}

func phoneSends(l *fakeLink, v any) {
	b, ok := v.([]byte)
	if !ok {
		b, _ = json.Marshal(v)
	}
	l.toDesk <- b
}

func phoneGets(t *testing.T, l *fakeLink) []byte {
	t.Helper()
	select {
	case b := <-l.toPhone:
		return b
	case <-time.After(5 * time.Second):
		t.Fatal("the phone got nothing")
		return nil
	}
}

func phoneResult(t *testing.T, l *fakeLink) protocol.Result {
	t.Helper()
	var r protocol.Result
	if b := phoneGets(t, l); json.Unmarshal(b, &r) != nil || r.Status == "" {
		t.Fatalf("not a result: %s", b)
	}
	return r
}

func phoneGetsClose(t *testing.T, l *fakeLink) {
	t.Helper()
	if b := phoneGets(t, l); string(b) != `{"close":true}` {
		t.Fatalf("got %s, want close", b)
	}
}

const waiting = "Waiting for a request (Enter: disconnect and show a new code, Ctrl-C: quit)"

func TestServiceServesTwoRequestsThenPhoneCloses(t *testing.T) {
	t.Parallel()
	l := newFakeLink("7-a-b", multiPhone)
	c := startService(t, time.Minute, l)
	c.waitOut("Connected to the phone. Check words: aardvark adroitness (your phone shows the same)", 1)

	phoneSends(l, identityRequest())
	c.waitOut("Send which key to the phone?", 1)
	c.typeLine("1\n")
	if r := phoneResult(t, l); r.Status != "success" || r.Identity == nil || r.Identity.Address != signerAddr.String() {
		t.Fatalf("identity: %+v", r)
	}

	phoneSends(l, requestJSON(t, newTx(callMsg()), nil))
	c.waitOut("Sign? [y/N]", 1)
	c.typeLine("y\n")
	if r := phoneResult(t, l); r.Status != "success" || r.Height == 0 {
		t.Fatalf("tx: %+v", r)
	}

	phoneSends(l, protocol.Close{Close: true})
	c.waitOut("The phone disconnected.", 1)
	c.waitAllocs(2)
	select {
	case b := <-l.toPhone:
		t.Fatalf("the phone got %s after closing", b)
	default:
	}
}

func TestServiceEnterDisconnects(t *testing.T) {
	t.Parallel()
	l := newFakeLink("7-a-b", multiPhone)
	c := startService(t, time.Minute, l)
	c.waitOut(waiting, 1)
	c.typeLine("\n")
	phoneGetsClose(t, l)
	c.waitOut("Disconnected.", 1)
	c.waitAllocs(2)
}

func TestServiceNonEmptyLineWhileIdle(t *testing.T) {
	t.Parallel()
	l := newFakeLink("7-a-b", multiPhone)
	c := startService(t, time.Minute, l)
	c.waitOut(waiting, 1)
	c.typeLine("hello\n")
	c.waitOut("Press Enter alone to disconnect.", 1)

	phoneSends(l, identityRequest())
	c.waitOut("Send which key to the phone?", 1)
	c.typeLine("1\n")
	if r := phoneResult(t, l); r.Status != "success" {
		t.Fatalf("%+v", r)
	}
}

func TestServiceReadPendingAtRequestAnswersReview(t *testing.T) {
	t.Parallel()
	l := newFakeLink("7-a-b", multiPhone)
	c := startService(t, time.Minute, l)
	c.waitOut(waiting, 1) // the idle wait has a read pending
	phoneSends(l, requestJSON(t, newTx(callMsg()), nil))
	c.waitOut("Sign? [y/N]", 1)
	c.typeLine("y\n")
	if r := phoneResult(t, l); r.Status != "success" {
		t.Fatalf("%+v\n%s", r, c.out.String())
	}
	if strings.Contains(c.out.String(), "Press Enter alone") {
		t.Fatalf("the answer went to the idle wait:\n%s", c.out.String())
	}
}

func TestServiceCtrlCWithRequestInFlight(t *testing.T) {
	t.Parallel()
	l := newFakeLink("7-a-b", multiPhone)
	c := startService(t, time.Minute, l)
	phoneSends(l, requestJSON(t, newTx(callMsg()), nil))
	c.waitOut("Sign? [y/N]", 1)
	c.cancel()
	if r := phoneResult(t, l); r.Status != "cancelled" {
		t.Fatalf("%+v", r)
	}
	phoneGetsClose(t, l)
	select {
	case err := <-c.done:
		if err != nil {
			t.Fatalf("run: %v", err)
		}
		c.done <- nil // for the cleanup
	case <-time.After(5 * time.Second):
		t.Fatal("run did not return")
	}
}

func TestServiceOldPhone(t *testing.T) {
	t.Parallel()
	l := newFakeLink("7-a-b", oldPhone)
	c := startService(t, time.Minute, l)
	phoneSends(l, requestJSON(t, newTx(callMsg()), nil))
	c.waitOut("Sign? [y/N]", 1)
	c.typeLine("y\n")
	if r := phoneResult(t, l); r.Status != "success" {
		t.Fatalf("%+v", r)
	}
	phoneSends(l, protocol.Received{Received: true})
	c.waitAllocs(2)
	if strings.Contains(c.out.String(), waiting) {
		t.Fatalf("waited for a 2nd request from a phone that sends one:\n%s", c.out.String())
	}
}

func TestServiceNewCodeOnTimeoutAndWrongCode(t *testing.T) {
	t.Parallel()
	slow := newFakeLink("1-slow-phone", multiPhone)
	slow.handshake = func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }
	wrong := newFakeLink("2-wrong-code", multiPhone)
	wrong.handshake = func(context.Context) error { return wormhole.ErrWrongCode }
	good := newFakeLink("3-good-code", multiPhone)
	c := startService(t, 100*time.Millisecond, slow, wrong, good)
	c.waitOut("No phone came; here is a new code.", 1)
	c.waitOut("Someone used a wrong code, so it is burned; here is a new one.", 1)
	c.waitOut("Connected to the phone.", 1)
	if c.allocations() != 3 {
		t.Fatalf("%d allocations", c.allocations())
	}
}

func TestServiceLinkLost(t *testing.T) {
	t.Parallel()
	l := newFakeLink("7-a-b", multiPhone)
	c := startService(t, time.Minute, l)
	c.waitOut(waiting, 1)
	l.recvErr <- wormhole.ErrMailboxLost
	c.waitOut("The channel to the phone is gone.", 1)
	c.waitAllocs(2)
}

func TestServiceStartupRelayError(t *testing.T) {
	t.Parallel()
	pc := newPipelineCase()
	p := pc.pairing(strings.NewReader(""), io.Discard)
	p.allocate = func(context.Context, protocol.Versions) (link, error) { return nil, errors.New("dial: refused") }
	if err := p.run(context.Background()); err == nil || !strings.Contains(err.Error(), "refused") {
		t.Fatalf("got %v", err)
	}
}

// A line typed while gnokey-pair waits for a phone (Enter, out of habit) must
// not end the link the phone opens next.
func TestServiceLineTypedBeforeThePhoneIsIgnored(t *testing.T) {
	t.Parallel()
	l := newFakeLink("7-a-b", multiPhone)
	joined := make(chan struct{})
	l.handshake = func(ctx context.Context) error {
		select {
		case <-joined:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	c := startService(t, time.Minute, l)
	c.waitOut("Waiting for the phone", 1)
	c.typeLine("\n")
	time.Sleep(50 * time.Millisecond)
	close(joined)
	c.waitOut(waiting, 1)
	phoneSends(l, identityRequest())
	c.waitOut("Send which key to the phone?", 1)
	c.typeLine("1\n")
	if r := phoneResult(t, l); r.Status != "success" {
		t.Fatalf("%+v\n%s", r, c.out.String())
	}
	if strings.Contains(c.out.String(), "Disconnected.") {
		t.Fatalf("a line typed before the phone ended its link:\n%s", c.out.String())
	}
}

// The relay losing the mailbox while gnokey-pair waits for a phone (the
// laptop slept past the relay's pruning) shows a new code, as a lost link
// does, rather than ending a service that runs until Ctrl-C.
func TestServiceNewCodeWhenTheMailboxIsLostBeforeThePhone(t *testing.T) {
	t.Parallel()
	lost := newFakeLink("1-lost-mailbox", multiPhone)
	lost.handshake = func(context.Context) error { return wormhole.ErrMailboxLost }
	good := newFakeLink("2-good-code", multiPhone)
	c := startService(t, time.Minute, lost, good)
	c.waitOut("The relay lost this code; here is a new one.", 1)
	c.waitOut("Connected to the phone.", 1)
	select {
	case err := <-c.done:
		t.Fatalf("the service ended: %v", err)
	default:
	}
}
