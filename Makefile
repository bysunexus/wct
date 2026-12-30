# WCT 构建与开发辅助。默认目标为 build（前端 + 后端）。
GO      ?= $(shell command -v go 2>/dev/null || echo /usr/local/go/bin/go)
NPM     ?= npm
CONFIG  ?= configs/config.yaml
WEB_DIR := web
DEMO_DIR := demo
DIST_DIR := internal/webui/dist
BIN     := bin/wct

.DEFAULT_GOAL := build

.PHONY: help web-install web demo-build demo backend build run dev-backend test vet fmt clean

help:
	@echo "make web-install  安装前端依赖 (web/)"
	@echo "make web          构建前端到 internal/webui/dist"
	@echo "make backend      构建后端二进制 bin/wct"
	@echo "make build        前端 + 后端（默认）"
	@echo "make run          构建并启动（使用 CONFIG=$(CONFIG)）"
	@echo "make dev-backend  不内嵌前端，用磁盘上的 web/dist 启动后端（先 make web）"
	@echo "make demo-build   构建独立演示页 demo/dist"
	@echo "make test         go test ./..."
	@echo "make vet          go vet ./..."
	@echo "make fmt          gofmt -w cmd internal"
	@echo "make clean        清理构建产物"

web-install:
	cd $(WEB_DIR) && (test -d node_modules || $(NPM) install)

web: web-install
	cd $(WEB_DIR) && $(NPM) run build
	rm -rf $(DIST_DIR)/assets $(DIST_DIR)/index.html $(DIST_DIR)/placeholder.txt
	cp -r $(WEB_DIR)/dist/. $(DIST_DIR)/

demo-build:
	cd $(DEMO_DIR) && (test -d node_modules || $(NPM) install) && $(NPM) run build

backend:
	CGO_ENABLED=0 $(GO) build -trimpath -o $(BIN) ./cmd/wct

build: web backend

run: build
	./$(BIN) --config $(CONFIG)

dev-backend:
	$(GO) run ./cmd/wct --config $(CONFIG) --static $(WEB_DIR)/dist

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

fmt:
	gofmt -w cmd internal

clean:
	rm -rf bin $(WEB_DIR)/dist
	rm -rf $(DIST_DIR)/assets $(DIST_DIR)/index.html
	echo "frontend not built; run: make web" > $(DIST_DIR)/placeholder.txt
