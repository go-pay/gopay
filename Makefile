GO ?= go

.PHONY: prepare fmt-check mod-verify vet test race build ci fuzz

# Only the explicit prepare step may download public dependencies.
prepare:
	$(GO) mod download
	$(GO) mod verify

fmt-check mod-verify vet test race build ci:
	GOPROXY=off GOWORK=off GOTOOLCHAIN=local $(GO) run -mod=readonly ./internal/paycheck $@

FUZZTIME ?= 10s

fuzz:
	GOPROXY=off GOWORK=off GOTOOLCHAIN=local $(GO) run -mod=readonly ./internal/paycheck fuzz "$(FUZZTIME)"
