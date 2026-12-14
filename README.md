# bank-queue

《算法与数据结构设计》课程设计第 6 题，银行窗口排队叫号系统。后端 Go + Gin + GORM + MySQL 8 + Redis，前端 Vue 3 + TypeScript + Element Plus。

## 功能

| 题目要求 | 实现 |
| --- | --- |
| 取号入队、按序叫号 | 定长循环队列，普通号与 VIP 号两条队列，窗口叫号按优先级出队 |
| 窗口状态管理 | 窗口状态机 IDLE / BUSY / PAUSED，暂停与恢复带校验 |
| 排队信息展示 | HTTP 快照接口加 WebSocket 推送，游客也能看到实时队列 |
| VIP 插队 | 插队标记只允许使用一次，写入号票与叫号历史 |
| 多窗口并发 | 单把互斥锁保护内存队列、Redis 号序与数据库写入 |
| 历史记录 | 每个窗口保留最近 10 条叫号记录，环形缓冲淘汰 |
| 数据持久化 | 号票、窗口、叫号历史、用户四张表，服务重启后恢复当天状态 |
| 角色注册 | 注册时选择普通客户、VIP、柜员、管理员，后三种需要各自的邀请口令 |
| 容量与窗口管理 | 管理员可调整每条队列的等待人数上限，可删除空闲窗口 |

题目之外补充的能力

- 双 token 鉴权，access 15 分钟，refresh 7 天，旋转时撤销整个 token family
- RBAC 四级角色 normal / vip / teller / admin，权限每次读库
- 游客免登录查看实时队列，取号才要求登录
- 令牌桶限流，登录失败计数与账号锁定
- 管理员后台，改角色、禁用账号、加窗口、查号票
- 队列容量可在后台调整，值写入 Redis 的 `queue:capacity`，重启后保持
- 取号幂等，同一 `request_id` 重复提交只落一张票
- WebSocket 全量快照加增量补丁，快照按 version 丢弃旧包，定向叫号事件单独去重

## 技术栈

| 层 | 选型 |
| --- | --- |
| HTTP | Gin |
| ORM | GORM，`TranslateError` 打开，唯一键冲突映射成领域错误 |
| 数据库 | MySQL 8，utf8mb4 |
| 缓存与号序 | Redis 9 客户端，库号 1 |
| 鉴权 | golang-jwt v5 + bcrypt |
| 实时推送 | gorilla/websocket |
| 配置 | Viper，读 `config/config.yaml` |
| 前端 | Vue 3 + Vite + Pinia + Element Plus + Axios |
| 测试 | 标准库 testing + miniredis，前端 Vitest + jsdom |

## 目录结构

```text
cmd/server/          入口，装配依赖
config/              config.yaml 与示例配置
internal/
  admin/             管理员业务
  config/            配置加载、MySQL、Redis 初始化
  domain/            领域错误与角色常量
  middleware/        JWT、RBAC、限流、request id
  model/             四张表的 GORM 定义
  queue/             循环队列、窗口状态机、排队服务、号票存取
  realtime/          WebSocket Hub 与连接
  router/            路由与依赖注入
  session/           refresh 旋转与登出
  user/              注册、登录、用户仓储
  ws/                WebSocket 握手入口
pkg/jwt/             令牌签发与解析
scripts/init.sql     建库建表脚本
web/                 前端工程
```

## 快速开始

需要先装好 Go 1.24+、Node 18+、MySQL 8、Redis。Redis 使用 1 号库，0 号库留给其它项目。

### 1. 建库建表

```bash
mysql -u root -p --default-character-set=utf8mb4 < scripts/init.sql
```

Windows 下 MySQL 默认不进 PATH，写完整路径

```bash
"/c/Program Files/MySQL/MySQL Server 8.0/bin/mysql" -u root -p --default-character-set=utf8mb4 < scripts/init.sql
```

脚本幂等，重复执行只补缺失的表，不清数据。服务启动时也会跑一次 `AutoMigrate`，表结构以脚本为准时不会产生变更。

### 2. 生成配置与密钥

仓库里只有模板，本地配置不进版本控制

```bash
cp config/config.example.yaml config/config.yaml
openssl rand -base64 48
```

把上一条命令的输出粘进 `jwt.secret`，再改两处与本机一致

```yaml
database:
  # CHANGE_ME 换成你本机 MySQL 的 root 密码
  dsn: "root:CHANGE_ME@tcp(127.0.0.1:3306)/bank_queue?parseTime=true&loc=Local&charset=utf8mb4"
redis:
  addr: "127.0.0.1:6379"
  # Redis 没设密码就留空串
  password: ""
  db: 1
```

还要填三个注册口令，分别对应 VIP、柜员、管理员。三串都要不少于 12 位，留空会导致启动失败

```bash
openssl rand -base64 12
```

```yaml
register:
  vip_code: "第一串"
  teller_code: "第二串"
  admin_code: "第三串"
```

`config/config.yaml` 含数据库密码、签名密钥与注册口令，已写进 `.gitignore`，不会被提交。仓库里保留的 `config/config.example.yaml` 只有占位值。

### 3. 启动后端

```bash
go run ./cmd/server
```

看到 `server started addr=:8080` 即成功。验证

```bash
curl http://127.0.0.1:8080/api/queue
```

### 4. 启动前端

```bash
cd web
npm install
npm run dev
```

打开 http://localhost:5173，Vite 已把 `/api` 代理到 8080，WebSocket 也走同一代理。

### 5. 注册账号

打开注册页就能选角色。普通客户直接注册，VIP、柜员、管理员需要输入配置里的对应口令。

| 角色 | 能做什么 | 注册方式 |
| --- | --- | --- |
| 普通客户 | 取号、看排队进度 | 直接注册 |
| VIP 客户 | 取号后有一次优先插队机会 | 选 VIP 并输入 `register.vip_code` |
| 柜员 | 叫号、完成、暂停、恢复窗口 | 选柜员并输入 `register.teller_code` |
| 管理员 | 改角色、禁用账号、加窗口、查号票 | 选管理员并输入 `register.admin_code` |

已经注册的账号要换角色，用管理员后台改，或者直接改库

```bash
mysql -u root -p -D bank_queue -e "UPDATE users SET role='admin' WHERE username='alice';"
```

角色存在库里，权限每次请求读库，改完刷新页面即可生效，不需要等 token 过期。管理员不能改自己的角色与状态，避免系统失去最后一个管理员。

## 用 make 简化命令

项目根目录有 `Makefile`，`make` 不带参数会列出全部命令

```bash
make db-init        # 建库建表
make run            # 启动后端
make web-install    # 安装前端依赖
make web-dev        # 启动前端
make test           # 后端测试
make check          # 后端 lint + 测试 + 前端 lint/类型/测试
make admin U=alice  # 提权管理员
```

Windows 默认没有 `make`，需要自行安装 GnuWin32 Make 或 MSYS2 的 make，并把 `make.exe` 放进 PATH。mysql 不在 PATH 时加一个变量覆盖

```bash
make db-init MYSQL="/c/Program Files/MySQL/MySQL Server 8.0/bin/mysql"
```

不想装 make 就按上一节的原始命令操作，两者等价。

## 配置与密钥

### 生成 JWT 密钥

`jwt.secret` 必须自己生成，任选一种方式

```bash
openssl rand -base64 48
```

```bash
# 没有 openssl 时
head -c 48 /dev/urandom | base64
```

```powershell
# PowerShell
[Convert]::ToBase64String((1..48 | ForEach-Object { Get-Random -Maximum 256 }))
```

装了 make 也可以直接 `make gen-secret`。把输出整行粘到 `config/config.yaml` 的 `jwt.secret`，不要带引号外的空格。

48 字节经 base64 编码后是 64 个字符。启动校验要求至少 32 字节，这是 HMAC-SHA256 的密钥长度下限，48 字节留了余量。密钥留空或短于 32 字节时启动直接失败，报错里会带上 `openssl rand -base64 48`。

### 哪些字段属于敏感信息

| 字段 | 泄露后果 |
| --- | --- |
| `database.dsn` | 数据库账号密码外泄，可直连改数据 |
| `redis.password` | 可读写 refresh 登记与号序，能伪造会话状态 |
| `jwt.secret` | 可签发任意用户的 access token，绕过全部鉴权 |

这三项只写在 `config/config.yaml`，该文件已被 `.gitignore` 忽略。仓库只保留 `config/config.example.yaml`，里面的 `secret` 是空串，`dsn` 里是 `CHANGE_ME` 占位。

### 用环境变量覆盖

部署时可以把敏感项放环境变量，配置文件只留普通参数。前缀是 `BANK_QUEUE_`，层级用下划线连接

```bash
export BANK_QUEUE_DATABASE_DSN="root:密码@tcp(127.0.0.1:3306)/bank_queue?parseTime=true&loc=Local&charset=utf8mb4"
export BANK_QUEUE_REDIS_PASSWORD="密码"
export BANK_QUEUE_JWT_SECRET="$(openssl rand -base64 48)"
go run ./cmd/server
```

可覆盖的键有 `server.addr`、`server.mode`、`database.dsn`、`redis.addr`、`redis.password`、`jwt.secret`、`jwt.access_ttl`、`jwt.refresh_ttl`。配置文件路径用 `BANK_QUEUE_CONFIG` 指向别处。

### 换密钥之后

已签发的 access 与 refresh 全部失效，所有用户需要重新登录。Redis 里的 refresh 登记不会被清，验签失败后也就用不上了。

## 接口

公开接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/health` | 存活检查 |
| GET | `/api/queue` | 当前排队快照，游客可读 |
| GET | `/api/queue/stats` | 平均等待与已服务数 |
| GET | `/api/queue/ring` | 循环队列内部结构，用于教学展示 |
| GET | `/api/queue/windows/:id/history` | 窗口最近叫号 |
| GET | `/api/ws/queue` | WebSocket 订阅，token 可选 |
| POST | `/api/register` | 注册，`role` 与 `invite_code` 决定账号角色 |
| POST | `/api/login` | 登录，返回双 token |
| POST | `/api/auth/refresh` | 刷新 access token |
| POST | `/api/auth/logout` | 登出并撤销 token family |

需要登录，角色为 normal 或 vip

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/users/me` | 本人资料，任意登录角色 |
| POST | `/api/tickets` | 取号，请求体带 `request_id` 做幂等 |
| GET | `/api/tickets/mine` | 本人当前号票 |
| POST | `/api/tickets/:ticket_no/insert` | VIP 插队，只能使用一次 |

需要 teller 或 admin

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/teller/windows/:id/call` | 叫号 |
| POST | `/api/teller/windows/:id/complete` | 完成办理 |
| POST | `/api/teller/windows/:id/pause` | 暂停 |
| POST | `/api/teller/windows/:id/resume` | 恢复 |

需要 admin

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET/POST | `/api/admin/windows` | 查看与新增窗口 |
| DELETE | `/api/admin/windows/:id` | 删除空闲窗口，忙碌或最后一个窗口会被拒绝 |
| GET | `/api/admin/settings/queue` | 读容量、历史上限与当前等待人数 |
| PATCH | `/api/admin/settings/queue` | 调整每条队列的等待人数上限 |
| GET | `/api/admin/users` | 用户列表 |
| GET | `/api/admin/tickets` | 当日号票 |
| PATCH | `/api/admin/users/:id/role` | 改角色 |
| PATCH | `/api/admin/users/:id/status` | 启用或禁用 |

## 测试

```bash
go test ./cmd/... ./internal/... ./pkg/...
cd web && npm run lint && npm run type-check && npm run test
```

后端测试用 miniredis 替身，不依赖真实 Redis。需要真实 MySQL 的集成测试由 `TEST_MYSQL_DSN` 环境变量控制，未设置时跳过。CI 在 `.github/workflows/ci.yml`，跑 gofmt、go vet、golangci-lint、`go test -race` 与前端三段校验。

## 多账号本地联调

同一浏览器开多个标签页，分别登录客户、VIP、柜员、管理员，验证取号、叫号、插队、暂停与容量调整是否联动。

```bash
# 新库先造测试账号（已存在会跳过），密码统一 12345678
bash scripts/seed_accounts.sh

# 一条命令跑完整个联动链路，只用 Python 标准库
python scripts/multi_account_demo.py
```

登录态存在 `sessionStorage` 而不是 `localStorage`，按标签页隔离，所以一个标签页一个账号，刷新不掉线。开发模式下登录页有四个「演示账号」按钮，点一下自动分配一个没被其它标签页占用的账号并登录：01 被占就换 02，依次类推，标签页关掉后账号自动释放。也可以用 `/login?as=teller_01` 预填。

Postman 集合在 `docs/postman/`，导入后按「认证 → 客户 → 柜员 → 管理员」顺序执行即可，令牌自动写进集合变量。完整剧本、接口清单、环境复位与排错见 `docs/多账号联动测试手册.md`。

## 常见问题

**`go run` 报 no Go files**

根目录没有 main 文件，入口在 `cmd/server`。在项目根目录执行 `go run ./cmd/server`，不要用 `go run .` 或 `go run main.go`。

**`load config: read config config/config.yaml: no such file`**

本地配置还没生成。执行 `cp config/config.example.yaml config/config.yaml`，再按「配置与密钥」填密码与密钥。

**`jwt.secret is required` 或 `must be at least 32 bytes`**

密钥没填或太短。执行 `openssl rand -base64 48`，把整行输出粘进 `jwt.secret`。

**`init database: Error 1045 Access denied`**

`config/config.yaml` 里的 DSN 密码与本机 MySQL 不一致。改 `dsn` 里的 `root:密码` 部分。

**`init redis: NOAUTH Authentication required`**

Redis 设了密码但配置里是空串。把 `redis.password` 填上。连不上或连错库会直接启动失败，不做降级。

**`Unknown database 'bank_queue'`**

没执行建库脚本，回到快速开始第 1 步。

**`listen tcp :8080: bind: address already in use`**

上一个进程还在跑。Windows 用 `netstat -ano | findstr :8080` 找 PID，再 `taskkill /PID <pid> /F`。

**注册时提示「邀请口令不正确」**

口令与该角色不匹配，或者配置里对应的 `register.*_code` 与预期不同。三种角色的口令互相独立，VIP 口令不能用于注册柜员。改完配置需要重启后端。

**页面右上角一直显示「轮询」而不是「实时」**

WebSocket 握手被 Origin 白名单拒绝了。`ws.origins` 里要包含浏览器地址栏里的来源，`localhost` 与 `127.0.0.1` 是两个不同的来源，两个都要写。改完配置需要重启后端。
