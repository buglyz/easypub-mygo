# Makefile for easypub-mygo
# 用法:
#   make                 默认构建当前平台 CLI 二进制到 bin/
#   make all             构建 linux/windows/darwin 六平台 CLI 到 dist/
#   make linux           仅 Linux amd64 + arm64 CLI 到 dist/
#   make windows         仅 Windows amd64 + arm64 CLI 到 dist/
#   make darwin          仅 macOS amd64 + arm64 CLI 到 dist/
#   make desktop         构建 Windows amd64 + arm64 桌面端到 dist/
#   make desktop-darwin  构建 macOS amd64 + arm64 .app.zip 桌面端到 dist/
#   make desktop-linux   构建 Linux amd64 + arm64 桌面端到 dist/
#   make desktop-all     构建全平台桌面端到 dist/
#   make test            运行所有测试
#   make run             构建并执行一次(示例)
#   make webui           仅构建并启动 WebUI(本地测试)
#   make docker          构建本地 Docker 镜像（默认入口为 WebUI）
#   make docker-run      运行本地 Docker WebUI
#   make clean           清理构建产物

VERSION ?= $(shell git describe --tags --always 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)
PKG := ./cmd/easypub
DESKTOP_PKG := ./cmd/easypub-desktop

.PHONY: all linux windows darwin desktop desktop-windows desktop-darwin desktop-linux desktop-all bin test run webui docker docker-run clean fmt vet

all: linux windows darwin

linux:
	@mkdir -p dist
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/easypub-linux-amd64 $(PKG)
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/easypub-linux-arm64 $(PKG)
	@echo "==> Linux CLI 二进制已构建至 dist/"

windows:
	@mkdir -p dist
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/easypub-windows-amd64.exe $(PKG)
	CGO_ENABLED=0 GOOS=windows GOARCH=arm64 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/easypub-windows-arm64.exe $(PKG)
	@echo "==> Windows CLI 二进制已构建至 dist/"

darwin:
	@mkdir -p dist
	CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/easypub-darwin-amd64 $(PKG)
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/easypub-darwin-arm64 $(PKG)
	@echo "==> macOS CLI 二进制已构建至 dist/"

# 构建现代原生桌面端 (MyGo + Onevra Native UI，纯 Go 无 cgo、零 WebView/Node 依赖)
desktop: desktop-windows

desktop-windows:
	@mkdir -p dist
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H windowsgui -X main.version=$(VERSION)" -o dist/easypub-desktop-windows-amd64.exe $(DESKTOP_PKG)
	CGO_ENABLED=0 GOOS=windows GOARCH=arm64 go build -trimpath -ldflags "-s -w -H windowsgui -X main.version=$(VERSION)" -o dist/easypub-desktop-windows-arm64.exe $(DESKTOP_PKG)
	@echo "==> Windows 原生桌面端已构建至 dist/"

desktop-darwin:
	@mkdir -p dist
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/easypub-desktop-darwin-arm64 $(DESKTOP_PKG)
	bash scripts/package-macos-app.sh dist/easypub-desktop-darwin-arm64 dist/pkg-arm64 "$(VERSION)" dist/easypub-desktop-darwin-arm64.app.zip
	CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/easypub-desktop-darwin-amd64 $(DESKTOP_PKG)
	bash scripts/package-macos-app.sh dist/easypub-desktop-darwin-amd64 dist/pkg-amd64 "$(VERSION)" dist/easypub-desktop-darwin-amd64.app.zip
	@echo "==> macOS 原生桌面端 .app.zip 已构建至 dist/"

desktop-linux:
	@mkdir -p dist
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/easypub-desktop-linux-amd64 $(DESKTOP_PKG)
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/easypub-desktop-linux-arm64 $(DESKTOP_PKG)
	@echo "==> Linux 原生桌面端已构建至 dist/"

desktop-all: desktop-windows desktop-darwin desktop-linux

bin:
	@mkdir -p bin
	go build -ldflags "$(LDFLAGS)" -o bin/easypub $(PKG)

run: bin
	./bin/easypub -i testdata/sample.txt -o testdata/sample.epub

webui: bin
	./bin/easypub serve -addr 127.0.0.1:8080

# 本地构建 Docker 镜像（默认启动 WebUI）
docker:
	docker build --build-arg VERSION=$(VERSION) -t easypub:$(VERSION) -t easypub:local .

# 运行本地镜像 WebUI: http://127.0.0.1:8080
docker-run:
	docker run --rm -p 8080:8080 -v "$(CURDIR)/.easypub-output:/data" easypub:local

test:
	go test ./... -count=1

fmt:
	go fmt ./...

vet:
	go vet ./...

clean:
	rm -rf bin
	rm -rf dist
	rm -f testdata/*.epub
	rm -rf .easypub-output
