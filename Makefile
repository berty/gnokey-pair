# Reference magic-wormhole mailbox server and client, for the wormhole tests.
venv := .venv

.PHONY: install
install:
	go install .

# Without test-deps, the wormhole tests that need a relay skip.
.PHONY: test
test:
	go test $(GOTEST_FLAGS) ./...

.PHONY: test-deps
test-deps: $(venv)

# Fails instead of skipping without the venv; run by
# .github/workflows/ci.yml.
.PHONY: test-relay
test-relay: $(venv)
	WORMHOLE_REQUIRE_RELAY=1 go test $(GOTEST_FLAGS) -race ./...

$(venv): relaytest/requirements.txt
	python3 -m venv $(venv)
	$(venv)/bin/pip install --quiet --requirement relaytest/requirements.txt
	touch $(venv)

# gnokey with sign-data (gnolang/gno#6322), from the gno that go.mod names:
# the identity proof of a sign-in needs it. Skip if your gnokey has sign-data.
.PHONY: install.gnokey
install.gnokey:
	go install github.com/gnolang/gno/gno.land/cmd/gnokey

.PHONY: lint
lint:
	@unformatted=$$(gofmt -l .); if [ -n "$$unformatted" ]; then echo "gofmt:"; echo "$$unformatted"; exit 1; fi
	go vet ./...
