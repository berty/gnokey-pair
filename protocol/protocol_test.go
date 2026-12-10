package protocol

import (
	"encoding/json"
	"testing"
)

func TestResultIdentityJSON(t *testing.T) {
	t.Parallel()
	b, err := json.Marshal(Result{Status: StatusSuccess, Identity: &Identity{Address: "g1abc", Name: "k"}})
	if want := `{"status":"success","identity":{"address":"g1abc","name":"k"}}`; err != nil || string(b) != want {
		t.Fatalf("got %s, %v", b, err)
	}
	b, err = json.Marshal(Close{Close: true})
	if err != nil || string(b) != `{"close":true}` {
		t.Fatalf("got %s, %v", b, err)
	}
}
