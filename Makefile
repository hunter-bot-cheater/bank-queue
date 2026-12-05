.PHONY: help run build test test-cover lint tidy check setup gen-secret gen-code db-init db-ping admin web-install web-dev web-build clean

# 显式列出 Go 包，避免 ./... 扫到 web/node_modules 里的第三方 .go 文件
GO_PKGS := ./cmd/... ./internal/... ./pkg/...

# MySQL 连接参数，换机器时只改这几个变量，不用改命令本身
# Windows 装完 MySQL 默认不进 PATH，mysql 找不到时用 MYSQL=完整路径 覆盖
MYSQL ?= mysql
DB_USER ?= root
DB_PASS ?= 123456
DB_HOST ?= 127.0.0.1
DB_PORT ?= 3306
DB_NAME ?= bank_queue

.DEFAULT_GOAL := help

help: ## 列出所有可用命令
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-12s\033[0m %s\n", $$1, $$2}'

run: ## 启动后端（http://localhost:8080）
	go run ./cmd/server

build: ## 编译后端到 bin/
	go build -o bin/bank-server ./cmd/server

test: ## 跑全部 Go 测试
	go test $(GO_PKGS)

test-cover: ## 跑测试并输出覆盖率
	go test -p 1 -cover $(GO_PKGS)

lint: ## 检查 gofmt 与静态问题
	@unformatted=$$(gofmt -l cmd internal pkg); \
	if [ -n "$$unformatted" ]; then \
		echo "以下文件没有用 gofmt 格式化："; \
		echo "$$unformatted"; \
		exit 1; \
	fi
	golangci-lint run $(GO_PKGS)

tidy: ## 整理 Go 依赖
	go mod tidy

check: lint test ## 后端与前端提交前全量校验
	cd web && npm run lint && npm run type-check && npm run test

setup: ## 从示例生成配置文件
	@if [ -f config/config.yaml ]; then \
		echo "config/config.yaml 已存在，跳过"; \
	else \
		cp config/config.example.yaml config/config.yaml; \
		echo "已生成 config/config.yaml"; \
		echo "接下来填 database.dsn 的密码、redis.password，并把下面这行填进 jwt.secret："; \
		echo; \
		openssl rand -base64 48 2>/dev/null || head -c 48 /dev/urandom | base64; \
		echo; \
		echo "再执行 make gen-code 三次，三串结果分别填进 register.vip_code、teller_code、admin_code"; \
	fi

gen-code: ## 生成注册邀请口令，粘贴到 register 段的三个字段
	@openssl rand -base64 12 2>/dev/null || head -c 12 /dev/urandom | base64

gen-secret: ## 生成 JWT 密钥，粘贴到 config/config.yaml 的 jwt.secret
	@openssl rand -base64 48 2>/dev/null || head -c 48 /dev/urandom | base64

db-init: ## 建库建表（执行 scripts/init.sql）
	MYSQL_PWD=$(DB_PASS) "$(MYSQL)" --default-character-set=utf8mb4 -h$(DB_HOST) -P$(DB_PORT) -u$(DB_USER) < scripts/init.sql
	@echo "数据库 $(DB_NAME) 初始化完成"

db-ping: ## 检查 MySQL 是否可连
	MYSQL_PWD=$(DB_PASS) "$(MYSQL)" -h$(DB_HOST) -P$(DB_PORT) -u$(DB_USER) -e "SELECT VERSION();"

admin: ## 把已注册用户提为管理员，用法 make admin U=alice
	@if [ -z "$(U)" ]; then echo "用法：make admin U=用户名"; exit 1; fi
	MYSQL_PWD=$(DB_PASS) "$(MYSQL)" -h$(DB_HOST) -P$(DB_PORT) -u$(DB_USER) -D $(DB_NAME) \
		-e "UPDATE users SET role='admin' WHERE username='$(U)'; SELECT id, username, role FROM users WHERE username='$(U)';"

web-install: ## 安装前端依赖
	cd web && npm install

web-dev: ## 启动前端开发服务（http://localhost:5173）
	cd web && npm run dev

web-build: ## 构建前端产物到 web/dist
	cd web && npm run build

clean: ## 清理编译产物与覆盖率文件
	rm -rf bin web/dist coverage.out
