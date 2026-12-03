.PHONY: all test vet build build-windows install clean

all: test

vet:
	go vet ./...

test: vet
	go test ./...

build:
	go build -o xezat ./cmd/xezat

build-windows:
	GOOS=windows GOARCH=amd64 go build -o xezat.exe ./cmd/xezat

install:
	go install ./cmd/xezat

clean:
	rm -f xezat xezat.exe
