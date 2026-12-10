package main

import (
	"context"
	"encoding/json"

	"github.com/berty/gnokey-pair/protocol"
	"github.com/berty/gnokey-pair/wormhole"
)

// link is the desktop's end of one channel to a phone: *wormhole.Channel,
// or a fake in tests.
type link interface {
	Code() string
	Handshake(ctx context.Context) error
	CheckWords() string
	PeerVersions() json.RawMessage
	Send([]byte) error
	Recv(ctx context.Context) ([]byte, error)
	Close(ctx context.Context) error
}

// allocateWormhole allocates a code on the relay.
func allocateWormhole(relay string) func(context.Context, protocol.Versions) (link, error) {
	return func(ctx context.Context, v protocol.Versions) (link, error) {
		ch, err := wormhole.Allocate(ctx, wormhole.Config{RelayURL: relay, Versions: protocol.AppVersions(v)})
		if err != nil {
			return nil, err
		}
		return ch, nil
	}
}

// peerMulti says whether the phone keeps the channel for several requests.
func peerMulti(raw json.RawMessage) bool {
	var all map[string]json.RawMessage
	var v protocol.Versions
	if json.Unmarshal(raw, &all) != nil || json.Unmarshal(all[protocol.VersionsKey], &v) != nil {
		return false
	}
	for _, f := range v.Features {
		if f == protocol.FeatureMulti {
			return true
		}
	}
	return false
}

// isClose says whether a message is the peer's Close.
func isClose(b []byte) bool {
	var c protocol.Close
	return json.Unmarshal(b, &c) == nil && c.Close
}
