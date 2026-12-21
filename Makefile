# Optional shortcuts for the Go commands used by developers and CI.
VERSION ?=
REPO ?=
APP := ./bin/gitkite$(if $(filter Windows_NT,$(OS)),.exe)

.DEFAULT_GOAL := build
.PHONY: fmt vet test check build run verify release
.NOTPARALLEL:

fmt:
	go fmt ./...

vet:
	go vet -mod=readonly ./...

test:
	go test -mod=readonly -count=1 ./...

check:
	go run ./tools/build check

build verify release:
	go run ./tools/build $@ $(if $(VERSION),-version "$(VERSION)")

run: build
	$(APP) $(if $(REPO),"$(REPO)")
