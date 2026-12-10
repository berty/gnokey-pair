package protocol

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// DefaultRelay is the gno.land mailbox server, the default of both ends.
const DefaultRelay = "wss://gnokey-pair.berty.io/v1"

// URIScheme starts what gnokey-pair's QR holds: gnopair:<code>?relay=<url>.
const URIScheme = "gnopair"

// PairingURI is what the QR holds. The relay is in it because both sides
// must use the same server.
func PairingURI(code, relay string) string {
	return URIScheme + ":" + code + "?relay=" + url.QueryEscape(relay)
}

// ParsePairingURI reads a PairingURI back. relay is empty when the URI names
// none; it is a ws:// or wss:// URL otherwise.
func ParsePairingURI(uri string) (code, relay string, err error) {
	rest, ok := strings.CutPrefix(uri, URIScheme+":")
	if !ok {
		return "", "", fmt.Errorf("not a %s: URI", URIScheme)
	}
	if strings.HasPrefix(rest, identityPrefix) {
		return "", "", errors.New("an identity QR, not a pairing code")
	}
	code, query, _ := strings.Cut(rest, "?")
	if code == "" {
		return "", "", errors.New("no code in the URI")
	}
	q, err := url.ParseQuery(query)
	if err != nil {
		return "", "", fmt.Errorf("URI query: %w", err)
	}
	relay = q.Get("relay")
	if relay != "" {
		u, err := url.Parse(relay)
		if err != nil || u.Scheme != "ws" && u.Scheme != "wss" || u.Host == "" {
			return "", "", fmt.Errorf("relay %q is not a ws:// or wss:// URL", relay)
		}
	}
	return code, relay, nil
}

const identityPrefix = "identity/"

// IdentityURI is what `gnokey-pair identity` shows as a QR:
// gnopair:identity/<address>?name=<key name>. A pairing code never contains
// "/", so the two cannot be confused.
func IdentityURI(address, name string) string {
	return URIScheme + ":" + identityPrefix + address + "?" + url.Values{"name": {name}}.Encode()
}

// IsIdentityURI says whether s is an IdentityURI (well formed or not).
func IsIdentityURI(s string) bool {
	return strings.HasPrefix(s, URIScheme+":"+identityPrefix)
}

// ParseIdentityURI reads an IdentityURI back. It checks only that both parts
// are there: what the address and the name may be is the receiver's to check.
func ParseIdentityURI(uri string) (address, name string, err error) {
	if !IsIdentityURI(uri) {
		return "", "", fmt.Errorf("not a %s:%s URI", URIScheme, identityPrefix)
	}
	rest := strings.TrimPrefix(uri, URIScheme+":"+identityPrefix)
	address, query, _ := strings.Cut(rest, "?")
	if address == "" {
		return "", "", errors.New("no address in the identity QR")
	}
	q, err := url.ParseQuery(query)
	if err != nil {
		return "", "", fmt.Errorf("identity QR query: %w", err)
	}
	if name = q.Get("name"); name == "" {
		return "", "", errors.New("no key name in the identity QR")
	}
	return address, name, nil
}
