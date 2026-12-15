package main

import (
	"fmt"
	"io"
	"math/big"
	"strings"
	"time"

	"github.com/berty/gnokey-pair/protocol"
	"github.com/gnolang/gno/gno.land/pkg/sdk/vm"
	"github.com/gnolang/gno/tm2/pkg/crypto"
	"github.com/gnolang/gno/tm2/pkg/sdk/auth"
	"github.com/gnolang/gno/tm2/pkg/sdk/bank"
	"github.com/gnolang/gno/tm2/pkg/std"
)

// review is everything the review shows. All of it comes from the decoded
// transaction, the chain or the keybase, except the requester, which is only
// a claimed label.
type review struct {
	req        *txRequest
	checkWords string
	remote     string
	key        *keyInfo         // nil when gnokey list could not be read
	params     map[int][]string // MsgCall parameter names by message index
	sessions   *[]session       // the signer's sessions; nil when unknown
	balance    std.Coins
	minFee     *std.Coin // nil when the gas price is unknown
	sim        simulation
	now        time.Time
	st         style
}

type simulation struct {
	gasUsed int64
	err     string // the chain's reason when it would fail
	skipped string // why it did not run
}

// line writes a label in column, then the value. Top-level labels and
// message details use their own columns.
func line(b *strings.Builder, column, label, format string, args ...any) {
	fmt.Fprintf(b, column, label)
	fmt.Fprintf(b, format+"\n", args...)
}

const (
	topColumn = "%-12s"
	msgColumn = "   %-13s"
)

func (r *review) render(w io.Writer) {
	var b strings.Builder
	st := r.st
	tx := r.req.tx
	reviewHeader(&b, st, r.checkWords)
	if r.req.Offline {
		line(&b, topColumn, "Offline", "%s", st.warn("your phone asked to sign without checking against the chain"))
	}

	requesterLine(&b, st, r.req.Requester)
	if r.req.Offline {
		line(&b, topColumn, "Network", "%s   %s", esc(r.req.ChainID), st.note("(not checked)"))
	} else {
		line(&b, topColumn, "Network", "%s via %s", esc(r.req.ChainID), esc(r.remote))
	}
	line(&b, topColumn, "Signer", "%s", signerValue(st, r.req.signer, r.key))
	if r.req.Offline {
		line(&b, topColumn, "Account", "number %d, sequence %d, %s", r.req.accountNumber, r.req.sequence, st.note("from the phone"))
	}
	if r.req.Mode == protocol.ModeSignTx {
		line(&b, topColumn, "Action", "%s", st.strong("sign only; the phone broadcasts"))
	} else {
		line(&b, topColumn, "Action", "%s", st.strong("sign and broadcast"))
	}
	b.WriteString("\n")

	for i, msg := range tx.Msgs {
		r.renderMsg(&b, i, msg)
	}
	b.WriteString("\n")

	if tx.Memo != "" {
		line(&b, topColumn, "Memo", "%s", quote(tx.Memo))
	}
	fee := tx.Fee.GasFee
	switch {
	case r.req.Offline:
		line(&b, topColumn, "Fee", "%s (gas %s); %s", formatCoin(fee), formatInt(tx.Fee.GasWanted), st.note("balance unknown"))
	default:
		line(&b, topColumn, "Fee", "%s (gas %s), balance %s", formatCoin(fee), formatInt(tx.Fee.GasWanted),
			formatAmount(big.NewInt(r.balance.AmountOf(fee.Denom)), fee.Denom))
		if fee.Amount > r.balance.AmountOf(fee.Denom) {
			line(&b, topColumn, "", "%s", st.warn("warning: the balance cannot pay this fee"))
		}
	}
	if r.minFee != nil && r.minFee.Denom == fee.Denom && big.NewInt(fee.Amount).Cmp(new(big.Int).Mul(big.NewInt(r.minFee.Amount), big.NewInt(10))) > 0 {
		line(&b, topColumn, "", "%s", st.warn("warning: more than 10 times the chain's minimum, "+formatCoin(*r.minFee)))
	}
	switch {
	case r.req.Offline:
		line(&b, topColumn, "Simulation", "%s", st.note("not run"))
	case r.sim.skipped != "":
		line(&b, topColumn, "Simulation", "%s", st.note("not run: "+esc(r.sim.skipped)))
	case r.sim.err != "":
		line(&b, topColumn, "Simulation", "%s", st.bad("would fail: "+esc(r.sim.err)))
	default:
		line(&b, topColumn, "Simulation", "%s, %s gas", st.good("ok"), formatInt(r.sim.gasUsed))
	}
	b.WriteString("\n")
	io.WriteString(w, b.String())
}

// reviewHeader opens a review: its title, and the check words to compare
// with the phone's.
func reviewHeader(b *strings.Builder, st style, words string) {
	b.WriteString(st.head("gnokey-pair: request from your phone") + "\n")
	fmt.Fprintf(b, "%s  %s      %s\n\n", st.prompt("Check words:"), st.match(strings.Join(strings.Fields(words), "  ")),
		st.note("(compare with the phone; stop if they differ)"))
}

// requesterLine states who claims to ask: a label the phone was given, not
// something verified.
func requesterLine(b *strings.Builder, st style, rq *protocol.Requester) {
	switch {
	case rq == nil || rq.Name == "" && rq.For == "":
		line(b, topColumn, "Requester", "%s", st.note("not stated"))
	case rq.For == "":
		line(b, topColumn, "Requester", "%s   %s", quote(rq.Name), st.note("(claimed, not verified)"))
	default:
		line(b, topColumn, "Requester", "%s for %s   %s", quote(rq.Name), quote(rq.For), st.note("(claimed, not verified)"))
	}
}

// signerValue is the signer's address, with its key name when gnokey list
// was read.
func signerValue(st style, signer crypto.Address, key *keyInfo) string {
	s := signer.String()
	if key != nil {
		s += "  " + quote(key.Name)
		if key.Type == "ledger" {
			s += " " + st.prompt("(Ledger: confirm on the device)")
		}
	}
	return s
}

func (r *review) renderMsg(b *strings.Builder, i int, msg std.Msg) {
	st := r.st
	n := fmt.Sprintf("%d. ", i+1)
	sub := func(label, format string, args ...any) { line(b, msgColumn, label, format, args...) }
	// head writes the message's title line: what it does, in bold.
	head := func(format string, args ...any) { b.WriteString(st.head(n+fmt.Sprintf(format, args...)) + "\n") }
	switch m := msg.(type) {
	case vm.MsgCall:
		head("Call  %s.%s", esc(m.PkgPath), esc(m.Func))
		names := r.params[i]
		for j, arg := range m.Args {
			label := fmt.Sprintf("#%d", j+1)
			if len(names) == len(m.Args) {
				label = esc(names[j])
			}
			sub("", "%s = %s", label, quote(arg))
		}
		if len(m.Args) > 0 && len(names) != len(m.Args) {
			sub("", "%s", st.note("(parameter names unavailable)"))
		}
		if !m.Send.IsZero() {
			sub("Send", "%s", formatCoins(m.Send))
		}
		if !m.MaxDeposit.IsZero() {
			sub("Max deposit", "%s", formatCoins(m.MaxDeposit))
		}
	case bank.MsgSend:
		head("Send  %s to %s", formatCoins(m.Amount), m.ToAddress)
	case bank.MsgMultiSend:
		head("Send to several recipients")
		for _, in := range m.Inputs {
			sub("From", "%s  %s", in.Address, formatCoins(in.Coins))
		}
		for _, out := range m.Outputs {
			sub("To", "%s  %s", out.Address, formatCoins(out.Coins))
		}
	case auth.MsgCreateSession:
		head("Create session  %s (%s)", crypto.PubKeyToBech32(m.SessionKey), m.SessionKey.Address())
		for _, e := range m.AllowPaths {
			if w := allowWarning(e); w != "" {
				sub("Allowed", "%s   %s", esc(e), st.warn("warning: "+w))
			} else {
				sub("Allowed", "%s", esc(e))
			}
		}
		sub("Budget", "%s", r.budget(m))
		if m.ExpiresAt == 0 {
			sub("Expires", "never   %s", st.warn("warning: valid until revoked"))
		} else {
			sub("Expires", "%s", r.expiry(m.ExpiresAt))
		}
	case auth.MsgRevokeSession:
		head("Revoke session  %s (%s)", crypto.PubKeyToBech32(m.SessionKey), m.SessionKey.Address())
		if r.sessions == nil {
			sub("", "%s", st.note(r.sessionsUnknown()))
			return
		}
		for _, s := range *r.sessions {
			if s.Address == m.SessionKey.Address() {
				sub("Allowed", "%s", escAll(s.AllowPaths))
				sub("Expires", "%s", r.expiry(s.ExpiresAt))
				return
			}
		}
		sub("", "%s", st.warn("warning: no such session on chain"))
	case auth.MsgRevokeAllSessions:
		if r.sessions == nil {
			head("Revoke all sessions")
			sub("", "%s", st.note(r.sessionsUnknown()))
			return
		}
		head("Revoke all sessions  %s on chain", plural(int64(len(*r.sessions)), "session"))
		for _, s := range *r.sessions {
			sub("Session", "%s  %s, expires %s", s.Address, escAll(s.AllowPaths), r.expiry(s.ExpiresAt))
		}
	}
}

func (r *review) sessionsUnknown() string {
	if r.req.Offline {
		return "(not shown offline: no node to read the sessions from)"
	}
	return "(sessions unknown: the node did not list them)"
}

// expiry states an absolute expiry and how far it is from now.
func (r *review) expiry(at int64) string {
	switch left := at - r.now.Unix(); {
	case at == 0:
		return "never"
	case left <= 0:
		return formatTime(at) + " (expired)"
	default:
		return fmt.Sprintf("%s (in %s)", formatTime(at), formatDuration(left))
	}
}

// budget states the spend limit in plain terms and its worst case over the
// whole lifetime, since the period resets for as long as the session lives.
func (r *review) budget(m auth.MsgCreateSession) string {
	switch {
	case m.SpendLimit.IsZero():
		return "none: the session cannot spend, not even its own gas"
	case m.SpendPeriod == 0:
		return formatCoins(m.SpendLimit) + " in total"
	}
	perPeriod := formatCoins(m.SpendLimit) + " per " + formatPeriod(m.SpendPeriod)
	if m.ExpiresAt == 0 {
		return perPeriod + ", with no upper bound: the session never expires"
	}
	life := m.ExpiresAt - r.now.Unix()
	windows := big.NewInt((life + m.SpendPeriod - 1) / m.SpendPeriod)
	worst := make([]string, len(m.SpendLimit))
	for i, c := range m.SpendLimit {
		worst[i] = formatAmount(new(big.Int).Mul(big.NewInt(c.Amount), windows), c.Denom)
	}
	return fmt.Sprintf("%s, at most %s over %s", perPeriod, strings.Join(worst, ", "), formatDuration(life))
}

// allowWarning flags the entries that let a session reach arbitrary code or
// move funds directly, as GnoConnect's review requires.
func allowWarning(entry string) string {
	switch entry {
	case "*":
		return "any message, including moving funds"
	case "vm/exec":
		return "calls to any realm"
	case "vm/run":
		return "runs arbitrary code"
	case "bank/send", "bank/multisend":
		return "moves funds directly"
	}
	return ""
}
