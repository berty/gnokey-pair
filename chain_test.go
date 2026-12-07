package main

import (
	"testing"

	"github.com/gnolang/gno/tm2/pkg/sdk"
	"github.com/gnolang/gno/tm2/pkg/std"
)

func TestReason(t *testing.T) {
	t.Parallel()
	r := sdk.ABCIResultFromError(std.ErrInsufficientCoins("insufficient account funds; 1ugnot < 2ugnot"))
	if got, want := reason(r.ResponseBase), "insufficient coins error: insufficient account funds; 1ugnot < 2ugnot"; got != want {
		t.Fatalf("%q", got)
	}
}

// A node from gno v1.8 logs a refused tx's reason alone, with no trace: the
// reason must still reach the user.
func TestReasonUntracedLog(t *testing.T) {
	t.Parallel()
	var r sdk.Result
	r.Error = sdk.ABCIError(std.ErrTxDecode("decode"))
	r.Log = "tx is not canonically encoded (upgrade your client to gno v1.7.1+)"
	if got, want := reason(r.ResponseBase), "tx decode error: tx is not canonically encoded (upgrade your client to gno v1.7.1+)"; got != want {
		t.Fatalf("%q", got)
	}
}

// An error dump with no message trace adds nothing but its stack.
func TestReasonDumpWithoutTrace(t *testing.T) {
	t.Parallel()
	var r sdk.Result
	r.Error = sdk.ABCIError(std.ErrTxDecode("decode"))
	r.Log = "--= Error =--\nData: std.TxDecodeError{}\nMsg Traces:\nStack Trace:\n    0  baseapp.go:1 sdk.runTx\n--= /Error =--"
	if got, want := reason(r.ResponseBase), "tx decode error"; got != want {
		t.Fatalf("%q", got)
	}
}
