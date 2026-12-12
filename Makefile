.PHONY: build build-linux build-windows build-macos vet clean

VERSION := $(shell git describe --tags --abbrev=0 2>/dev/null || echo dev)
LDFLAGS := -X main.appVersion=$(VERSION)

# Сборка для текущей ОС
build:
	go build -ldflags "$(LDFLAGS)" -o sftp-gui .

# Сборка для Linux (amd64)
build-linux:
	CGO_ENABLED=1 GOOS=linux GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o sftp-gui-linux .

# Сборка для Windows (amd64)
build-windows:
	CGO_ENABLED=1 GOOS=windows GOARCH=amd64 CC=x86_64-w64-mingw32-gcc go build -ldflags "$(LDFLAGS)" -o sftp-gui.exe .

# Сборка для macOS (собирается на самом Mac)
build-macos:
	CGO_ENABLED=1 GOOS=darwin GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o sftp-gui-macos .

vet:
	go vet ./...

clean:
	rm -f sftp-gui sftp-gui-linux sftp-gui.exe sftp-gui-macos