.PHONY: run build test test-cover lint tidy web-dev web-build

# 显式列出 Go 包，避免 ./... 扫到 web/node_modules 里的第三方 .go 文件
GO_PKGS := ./cmd/... ./internal/... ./pkg/...

run: ## 启动后端服务
	go run ./cmd/server

build: ## 编译后端到 bin/
	go build -o bin/bank-server ./cmd/server

test: ## 跑全部测试
	go test $(GO_PKGS)

test-cover: ## 查看覆盖率
	go test -p 1 -cover $(GO_PKGS)

lint: ## 检查格式与静态问题
	@unformatted=$$(gofmt -l cmd internal pkg); \
	if [ -n "$$unformatted" ]; then \
		echo "以下文件没有用 gofmt 格式化："; \
		echo "$$unformatted"; \
		exit 1; \
	fi
	golangci-lint run $(GO_PKGS)

tidy: ## 整理依赖
	go mod tidy

web-dev: ## 启动前端开发服务
	cd web && npm run dev

web-build: ## 构建前端产物
	cd web && npm run build
