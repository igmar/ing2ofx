# ing2ofx: build, test and check.
#
#   make          build the program
#   make test     run the tests
#   make check    formatting, go vet and the tests (what CI runs)
#   make install  install into $(go env GOBIN) or $(go env GOPATH)/bin
#   make clean    remove the built program

GO     ?= go
BINARY := ing2ofx$(shell $(GO) env GOEXE)

.PHONY: all build test vet fmt fmt-check check install clean

all: build

build:
	$(GO) build -o $(BINARY) .

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

fmt:
	gofmt -w .

fmt-check:
	@unformatted=$$(gofmt -l .); \
	if [ -n "$$unformatted" ]; then \
		echo "not gofmt-formatted (run 'make fmt'):"; echo "$$unformatted"; exit 1; \
	fi

check: fmt-check vet test

install:
	$(GO) install .

clean:
	rm -f $(BINARY)
