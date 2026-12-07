# goim 业务后端技术选型与架构方案

| 项 | 值 |
|---|---|
| 文档类型 | 技术选型 + 架构设计（含实现状态标注） |
| 版本 | v1.2 |
| 日期 | 2026-11-27 |
| 适用客户端 | Web 聊天室、桌面端、后续 iOS/Android |
| 服务代号 | `goim-business` |
| 前置结论 | IM 连接与消息通道继续由 goim 承担；本服务只做业务后端 |

**实现状态图例**：✅ 已实现（当前仓库代码可验证）｜⏳ 规划中（仅有设计/契约，代码未落地）｜❌ 不做（明确不进入当前实现范围）。

> 立项阶段的工作区客户端契约取证材料未随本仓库归档。本文涉及 goim 侧行为的描述（如 admin token、`/im/token`、消息与会话接口）属于蓝图与外部依赖约定，落地前需按 goim 仓库实际接口复核；本文涉及本仓库的部分一律以当前代码为准。

---

## 1. 结论摘要

### 1.1 一句话方案

新建一个 **Go + gin + gorm/MySQL + Redis + zap + Prometheus 的模块化单体服务 `goim-business`**，作为账号与业务身份的唯一事实源。**业务 userID 直接复用为 IM userID，不做任何映射**；通过服务端持有的 admin 凭证向 goim 兑换 IM token，让 Web/桌面端用 `LoginWithToken` 接入，彻底移除前端内置的 `adminSecret`。

**当前落地状态（2026-11-27）**：**A 档已基本完成**。账号与鉴权、IM token 兑换与账号开通、资料同步、设备、客户端配置、文件（头像 / 聊天图片 / 聊天文件 / 业务附件，含分片、软删与对象回收）均已注册路由并有单测与迁移；聊天资源已改为会话成员可见（`conversation_id` + 成员鉴权）。剩余 A 档收尾项：资料扩展字段（`PUT /profile/me/extended`）、端到端联调与发布门禁。**B 档（通知/推送、管理端、关系链风控）仍只保留契约、不注册路由**，C 档继续委托 goim。本文保留完整蓝图，并逐章标注状态；后续排期见 §15。

### 1.2 实现状态总览

| 能力域 | 状态 | 代码依据 / 说明 |
|---|---|---|
| 账号与会话 | ✅ 已实现 | `internal/handler/account`、`internal/service/account`、三张 `account_*` 表 |
| 鉴权 | ✅ 已实现 | HS256 access JWT + Redis 会话活跃标记 + refresh 轮换/重放检测 |
| 限流 | ✅ 已实现 | 登录/注册按 IP 固定窗口限流，失败关闭；登录失败按账号锁定 |
| 可观测 | ✅ 已实现 | zap JSON、request_id、Recovery、Prometheus 指标、`/healthz`、`/readyz` |
| 交付 | ✅ 已实现 | Makefile、Dockerfile、compose、GitHub Actions、migrations + `cmd/{api,migrate,cron}` |
| IM 凭证兑换 / 账号开通 | ✅ 已实现 | `internal/client/goim`、`internal/handler/account`（IM handler）、`internal/cache/im_token_cache.go`；IM 开通 outbox 补偿 ✅；资料同步 `profile_sync` ✅ |
| 用户资料 | ✅ 最小闭环 | `/profile` 路由 + `profile_sync` outbox；头像走 `/files` 上传后写 `avatar_key`；展示用公开 `avatarUrl` |
| 设备 | ✅ 已实现 | `account_devices` 表随注册/登录自动登记；`/devices` 列表与移除（移除同时撤销该设备会话） |
| 客户端配置 | ✅ 已实现 | `client_configs` 表 + `/client-config`、`/client-config/schema`；版本化 ETag 与 304 |
| 文件 | ✅ 已实现 | `file_objects`（含 `conversation_id`）+ RustFS/S3 单文件与分片预签名；头像公开、聊天资源仅会话成员、附件仅本人；pending 过期与删除态对象由 cron 回收 |
| 好友关系 | ✅ 已实现（BFF + 业务扩展表） | `/friends` 转发 goim 关系链：好友列表、申请收发与处理、删除好友、用户搜索、黑名单；`friend_relations`、`friend_blacks` 只存备注与留痕；备注未开放 |
| 通知 / 推送 | ⏳ 规划中 | 无 `notifications` 表、无投递逻辑 |
| 管理端 / OAuth | ⏳ 规划中 | 无管理端路由与角色体系 |
| 多租户 | ❌ 不做 | 首版单租户，依赖 goim 多租户改造后再评估 |

### 1.3 首版目标范围与当前落地状态

**划分原则**：首版只实现“Web/桌面能安全登录、能聊天、资料能显示”的最小闭环。凡是不阻塞这条链路的业务域，接口契约一次铺全，实现留到后续版本。

| 能力 | 首版做法 | 为什么是核心 | 状态 |
|---|---|---|---|
| 账号与鉴权 | 自建 access JWT（默认 15 分钟）+ 不透明 refresh token（默认 30 天，轮换 + 重放检测） | goim 只有 24h access token，无 refresh；终端必须有自己的登录态 | ✅ 已实现 |
| IM 凭证兑换 | `POST /biz-api/v1/im/token`，服务端缓存 admin token 并向 goim 换取 user token | 不解决这一条，前端就只能继续内置 adminSecret，属于阻塞项 | ✅ 已实现（含 Web 客户端 `loginWithToken` 接入） |
| IM 账号开通 | 注册后同步调用 goim `/user/user_register`，失败进入 outbox 补偿，也可通过 `/im/retry` 手动重试 | 没有 IM user 投影，资料/会话/推送都查不到人 | ✅ 已实现（开通 outbox ✅；资料变更同步 ✅） |
| 用户资料（最小） | 昵称、头像 fileId、bio；MySQL 为事实源，goim 为投影 | 聊天界面必须显示昵称/头像 | ✅ 已实现（头像上传 `/files` 与公开 `avatarUrl` 已就绪） |
| 设备注册 | deviceID、平台、版本、最后活跃；支撑多端会话与踢出 | 多端登录是 Web + 桌面的现实场景 | ✅ 已实现（`account_devices`，移除设备即踢出该设备会话） |
| 客户端配置 | IM 地址、平台映射、上传限制、功能开关；版本 + ETag | 客户端换环境/开关不能靠重新发版 | ✅ 已实现（`client_configs` + ETag/304；配置表缺失回退内置默认值） |
| 文件（头像 + 附件 + 聊天资源） | 复用 RustFS：单文件 PUT + 分片上传 + 现签 GET；公开资源统一 `public/` 命名空间 | 头像走单文件并直接使用公开 URL；业务附件走分片；聊天图片/文件走 `chat_image`、`chat_file`，绑定会话且仅会话成员可兑换短时 URL | ✅ 已实现（孤儿与删除态对象回收 ✅） |
| 可观测与交付 | 日志、request_id、Prometheus、健康检查、迁移、单测、compose、CI、镜像、优雅启停 | 上线门槛，不属于业务功能但不能省 | ✅ 已实现（详见 §4.11~§4.13） |

### 1.4 只定义契约、首版不实现

| 业务域 | 首版状态 | 后续补齐的扩展点 |
|---|---|---|
| 会话列表 / 会话扩展属性 | goim 已实现主体，业务侧只给 BFF/扩展契约 | `conversation-ext`：置顶分组、标签、业务备注；仍以 goim 会话为权威 |
| 消息历史 / 搜索 / 归档 | goim 已实现 `/msg/pull_msg_by_seq`、`/msg/search_msg` | 管理端检索、长期归档索引、合规导出 |
| 好友关系 | ✅ 已实现（`/friends` 转发 goim 关系链 + 业务扩展表） | 好友备注、企业通讯录映射、关系链风控 |
| 群组管理 | goim 已实现，业务侧不重复 | 业务侧仅做“组织架构/企业通讯录”映射（如未来需要） |
| 通知 / 公告 / 推送 | 只给契约，首版不投递 | 站内信列表、公告、厂商推送（JPush/FCM）、免打扰与折叠 |
| 管理后台 | 只给契约与 OpenAPI，首版不实现（可选先做登录） | 用户/会话/文件/配置/审计/统计，按角色逐步开放 |
| OAuth / 短信登录 | 只给契约与表结构预留 | 第三方身份绑定、验证码服务商接入 |
| 多租户 | ❌ 不做 | 依赖 goim 多租户改造落地后再引入 tenant 维度 |

其余后置项：独立 Kafka/异步队列、APNs/FCM 业务推送、管理后台前端、全链路 OTel Collector、CDN、灰度平台、数据仓库与埋点。

### 1.5 立项时识别的既有问题（✅ 已整改，Web 客户端已切换业务登录）

1. **`goim-web-chat/.env.local` 明文内置 `VITE_GOIM_ADMIN_SECRET`**，且 `useGoim.ts` 用 `client.login(userID)` 走 admin bootstrap。任何访问者都可为任意 userID 签发 IM token。上线前必须轮换该 secret，并改为业务后端下发 user token。
2. **Web 端平台 ID 错用 1（iOS）**，应为 5（Web）。否则多端会话、token key、推送 token 全部串平台。
3. **goim 是 MongoDB，业务是 MySQL**：用户资料必须单向同步（业务 → goim），禁止双写。

> 上述问题来自立项取证材料；Web 客户端已完成整改：移除 `VITE_GOIM_ADMIN_SECRET`、改为业务账号登录 + `POST /im/token` + `LoginWithToken`、平台 ID 改为 5。其余仓库（桌面/移动）接入时复用同一约定。

---

## 2. 现状与边界

### 2.1 客户端真实链路（✅ 代码链路已贯通）

```
Web / 桌面
  │ 1. 业务登录（账号密码 / 刷新令牌）
  ▼
goim-business  ── admin token ──▶ im-api /auth/get_user_token
  │                                      │
  │ 2. 返回 {accessToken, imToken, wsUrl} │
  ▼                                      ▼
客户端 SDK ── LoginWithToken(userID, imToken) ──▶ WS 50001
  │
  ├─ 收发消息：WS 1001/1002/1003 + 2001 推送
  ├─ 会话列表：HTTP /conversation/get_all_conversations
  ├─ 历史消息：本地 SQLite/IndexedDB + /msg/pull_msg_by_seq
  └─ 文件上传：biz /files/presign 或 /files/multipart/presign → 直传 RustFS
```

**当前状态**：客户端 `POST /biz-api/v1/account/register|login|refresh` 获得业务 access token → `POST /biz-api/v1/im/token` 兑换 IM token → `LoginWithToken`；资料、设备、客户端配置、文件上传均已有业务接口（✅）。剩余为环境上的端到端联调与发布门禁（⏳）。

### 2.2 职责边界（明确做/不做）

| 能力 | goim-business | goim | 说明 | 状态 |
|---|---|---|---|---|
| 账号密码、注册、登录、refresh、登出 | ✅ 唯一事实源 | ❌ | goim 的 user 是 IM 投影 | ✅ 已实现 |
| IM token 签发 | ✅ 兑换并缓存 | ✅ 实际签发 | 业务不持有 goim JWT 签名密钥，避免越权 | ✅ 已实现 |
| 用户资料 | ✅ 写 MySQL | ✅ 读投影 | 单向同步（MySQL → goim `update_user_info`，outbox 补偿） | ✅ 最小闭环 |
| 好友关系 | ✅ 只存业务扩展字段 | ✅ 关系事实源 | 列表/黑名单完全走 goim；`friend_relations`/`friend_blacks` 仅存备注与留痕，不做镜像 | ✅ 已实现（§8.7） |
| 群/会话/消息 | ❌ 不落库 | ✅ | 业务只在管理端做只读检索/聚合 | ❌ 不做（B/C 档） |
| 文件字节 | ❌ 不代理 | ✅ RustFS 直传 | 业务只做签名与元数据 | ✅ 已实现 |
| 设备与多端会话 | ✅ | ✅ IM 连接维度 | 业务管账号会话，goim 管连接 | ✅ 业务会话 + 设备表 |
| 业务通知/公告 | 首版只给契约 | ✅ `/msg/send_business_notification` 投递 | 不在业务侧重造投递通道 | ⏳ 规划中 |
| 管理后台 | 首版只给契约 | 部分只读复用 | 转正后业务后台不直接写 Mongo | ⏳ 规划中 |
| 离线推送 | 首版不接厂商 | ✅ im-push | 后置按业务通知需要再评估 | ⏳ 规划中 |

### 2.3 业务后端必须补充的“现状未覆盖职责”

1. **IM 账号开通器（User Provisioning）**（✅）：注册后同步 goim user，失败可重试，状态可查询。**业务 userID 即 IM userID**，开通时原样写入，不生成第二套 ID。当前已写入 `account_users.im_status/im_synced_at`；注册事务内同时写通用 `outbox_events`，独立 `cmd/cron` 进程按退避策略补偿（✅）；注销同步（`purge_im_user`，placeholder 模式）✅。
2. **IM Token Broker**（✅）：admin token 缓存、按会话（sid）兑换并复用 user token、IP 限频。
3. **设备注册表**（✅）：`account_devices` 记录 deviceID、平台、版本、推送 token（预留）、最后活跃时间；注册与登录自动登记，支撑多端踢出与后续推送。
4. **业务文件资产**（✅）：头像、聊天图片、聊天文件与业务附件已实现；聊天资源统一走 biz 并绑定 `conversationId`，仅会话成员可换 URL，不再回退 goim `/third/*`；后续扩展反馈截图、后台素材、配额与审计。
5. **配置中心**（✅）：`client_configs` 提供客户端配置、功能开关、IM 地址与平台映射，版本化 ETag 下发；管理端写接口尚未开放，暂由运营 SQL 递增版本。
6. **审计日志**（⏳）：管理端写操作留痕（谁、何时、对谁、做了什么、request_id）；B 档转正时启用。
7. **账号生命周期**（✅ 注销 / ⏳ 冻结解冻与导出）：`DELETE /account` 注销后立即下线并同步 IM，冷却期（默认 15 天）结束后由 `account_purge` 任务物理清除资料、凭证、会话与设备，并把文件置为删除交由清理任务回收；冻结登录检查已实现，解冻与数据导出仍 ⏳。

### 2.4 业务域全景与实现状态

> 业务域按完整范围设计；实现按“是否阻塞登录聊天闭环”分三档：
> **A 档（原首版实现）** / **B 档（契约先行，仅文档，不注册路由）** / **C 档（委托 goim，业务侧不建实现）**。
> 本表新增“当前状态”列：A 档已基本完成，但实现细节仍以代码为准。

| 业务域 | 分档 | 当前状态 | 首版行为 | 扩展点 |
|---|---|---|---|---|
| 账号 / 会话 / 令牌 | A | ✅ 已实现 | 注册、登录、刷新、登出、会话列表、踢会话、改密、注销（冷却期 + 异步清除） | OAuth、短信、2FA、解冻与数据导出 |
| IM 凭证 | A | ✅ 已实现 | admin token 缓存 + user token 兑换（Redis 缓存/限流）+ 状态查询与手动重试 | 多租户 issuer、按 App 的 secret |
| 用户资料 | A（最小） | ✅ 已实现 | 昵称/头像 key/bio；批量公开资料（`/profile` 路由已注册） | 扩展字段、敏感词、资料审核 |
| 设备 | A（最小） | ✅ 已实现 | 注册/登录自动登记、列表、移除并踢出设备会话 | 推送 token、设备风控 |
| 客户端配置 | A | ✅ 已实现 | 版本化配置 + ETag + 304 + schema | 灰度、按用户/租户覆盖、A/B |
| 文件 | A | ✅ 已实现 | 单文件/分片预签名、complete 校验、会话成员鉴权、对象回收 | 配额、审核、CDN、反馈截图 |
| 会话 | C + B | ❌ 不做（委托 goim） | 契约给 BFF/扩展；实现委托 goim | 置顶分组、标签、业务备注 |
| 消息历史/搜索 | C + B | ❌ 不做（委托 goim） | 契约给管理端检索；客户端走 SDK | 归档、全文检索、合规导出 |
| 好友关系 | A（BFF + 业务扩展表） | ✅ 已实现 | `/friends` 提供好友列表、申请收发与处理、删除好友、用户搜索、黑名单；事实源在 goim，业务侧只落备注与留痕 | 好友备注、企业通讯录映射、举报联动 |
| 群组 | C | ❌ 不做 | 不建实现，契约标注委托 | 企业通讯录映射 |
| 通知/公告/推送 | B | ⏳ 规划中 | 只给契约，不注册路由 | 站内信、厂商推送、免打扰 |
| 管理后台 | B | ⏳ 规划中 | 只给契约，首版不实现 | RBAC、审计、统计、批量操作 |
| 关系链风控/举报 | B | ⏳ 规划中 | 只给契约 | 举报、拉黑联动、内容审核 |

分档的落地约束：

- **A 档**要求完整实现、单测与迁移；除“资料扩展字段”外，A 档各域均已达到该标准，剩余为端到端联调与发布门禁。
- **B 档**只在文档/契约中定义 path/method/schema；**首版不注册路由、不做 9003 占位**，避免无意义的路由与测试开销。
- **C 档**在文档中标注委托 goim，业务后端**不注册同名路由**，避免与 SDK 路径冲突。
- 新增/转正一个 B 档域时，再补 handler 与契约状态标记，不改契约路径。

---

## 3. 总体架构

### 3.1 部署拓扑（目标蓝图 ⏳；当前进程形态 ✅）

```
                    ┌───────────────┐
   Web / 桌面 / App │  Nginx / GW   │  统一入口，按路径分流
                    └───┬───────┬───┘
        /biz-api/v1/account │   │ /api/v1/auth|user|msg|conversation|third
        /biz-api/v1/profile │   │ /ws
        /biz-api/v1/im      ▼   ▼
        /biz-api/v1/files  ┌──────────────┐      ┌──────────────┐
        /biz-api/v1/admin  │ goim-business│      │   im-api     │
                       │  (本服务)    │─────▶│  (18880)     │
                       └──┬───┬───┬───┘      └──┬───────────┘
                          │   │   │             │ gRPC/Etcd
                       MySQL │  Redis          ▼
                          │   │            auth/user/msg/...
                          │   └── RustFS（预签名，业务桶）
                          └── cron 进程（独立部署）
```

- **API 与 cron 分进程、同镜像**：`cmd/api` 只提供 HTTP 服务，`cmd/cron` 只运行定时任务（当前为 IM 开通 outbox 补偿）；两者共用同一镜像与配置，部署时用不同 command 启动，可各自独立扩缩容。cron 使用 `robfig/cron/v3` 的 `@every` 调度，并用 `internal/pkg/lock` 的 Redis 分布式锁保证同一时刻只有一个实例执行；`im.base_url` 为空时 cron 打印日志后正常退出；其余 worker 为规划项 ⏳。
- **路径隔离**：goim SDK 与 im-api 占用 `/api/v1`，业务接口统一使用 `/biz-api/v1`，网关可按前缀分流，无需改 SDK 常量。
- **无状态**：会话状态在 MySQL + Redis，实例可水平扩容。

### 3.2 实际请求处理链（✅ 已实现）

```
gin.New()
  → SetTrustedProxies(server.trusted_proxies)
  → Recovery
  → RequestID
  → AccessLog
  → Metrics
  → CORS
  → MaxBytesReader（server.max_body_bytes > 0 时）
  → /biz-api/v1 路由组
       ├─ POST /account/register → RateLimit.Register → Handler
       ├─ POST /account/login    → RateLimit.Login    → Handler
       ├─ POST /account/refresh  → Handler
       └─ 认证子组 → Authenticator（校验 JWT + 会话活跃，注入 reqctx.Session）→ Handler
  → Service → Repository(gorm/MySQL) / Redis
```

原则：中间件只做横切；业务判断全部在 service/domain；repository 不返回 HTTP 语义；外部系统适配统一放 `client`（goim HTTP 客户端）与 `adapter`（把外部客户端适配为业务端口）。

鉴权通过后 `Authenticator` 会把登录会话（userID/sid/platform/deviceID）写入 `Request.Context()`（`internal/pkg/reqctx`）；
service/adapter 不依赖 gin，用户发起的 IM 调用据此用「当前会话的 IM token」调用 goim，缺会话时直接失败而不回退 admin token。

### 3.3 当前运行时拓扑（✅ 已实现）

单个 `cmd/api` 进程启动三个 HTTP Server，由 `internal/pkg/run.Group` 统一管理生命周期（IM outbox 补偿已移出 API，改由独立 `cmd/cron` 进程运行）：

| Server | 地址配置 | 默认端口 | 用途 |
|---|---|---|---|
| API | `server.http_addr` | 18180 | `/biz-api/v1` 业务接口 |
| Probe | `server.probe_addr` | 18181 | `/healthz`、`/readyz` |
| Metrics | `server.metrics_addr` | 19191 | `/metrics`（Prometheus 抓取） |

启动顺序：加载配置 → 初始化 zap → 连接 MySQL/Redis（各 5s Ping 超时）→ 装配 `app.App` → 启动三个 Server。任一 Server 异常退出都会触发其他 Server 的优雅关闭（SIGINT/SIGTERM）。

---

## 4. 技术选型决策

> 每项只给一个推荐结论与理由，不铺开候选清单。标注“当前版本”的项以 `go.mod` / 配置文件为准。

### 4.1 语言 / Web 框架 / ORM（✅ 已实现）

| 项 | 当前结论 | 理由 |
|---|---|---|
| 语言 | Go **1.24.0**（`go.mod` 指令） | 与当前工具链一致；实际依赖按 go 1.24 解析 |
| Web | gin **v1.10.0** | 与 im-api 一致，团队零迁移成本；中间件生态成熟 |
| ORM | gorm **v1.25.12** + `gorm.io/driver/mysql` **v1.5.7** | 用 Repository 层隔离，不把 gorm 泄漏到 handler/service |
| MySQL | MySQL 8.x（本地 compose 使用 **mysql:8.4**），`utf8mb4_0900_ai_ci`，InnoDB | 事务、唯一约束满足账号域需求 |
| Redis | Redis 7.x（compose 使用 **redis:7-alpine**），`go-redis/v9` **v9.7.0** | 会话活跃标记、限流、登录失败计数 |

**分层形态**：模块化单体（modular monolith）。当前是“领域模型 + 应用服务 + 仓储实现”的轻量分层：`internal/domain/account` 定义实体/值对象与聚合仓储端口（用户、凭证、会话），`internal/service/ports` 定义缓存、事务、外部客户端与 outbox 投递端口，`internal/repository/account` 提供 gorm 实现。没有 `internal/usecase`，也不采用 DDD 四层重型模板。

### 4.2 配置管理（✅ 已实现，多环境 staging 仅保留支持）

**结论：`spf13/viper` v1.19.0 + 分层 YAML + 环境变量覆盖 + 启动期强校验。**

真实文件与加载顺序：

1. `etc/base.yaml` —— 所有环境共享默认值。
2. `etc/{env}.yaml` —— 环境差异；不存在时忽略（当前仓库只有 `dev.yaml`、`prod.yaml`）。
3. 环境变量 —— 前缀 `GOIM_BIZ_`，层级分隔符 `.` 替换为 `__`（例如 `GOIM_BIZ_MYSQL__DSN`）。
4. `Config.Validate()` 强校验，缺失/越界直接退出。

配置键（以 `internal/config/config.go` 为准）：

| 段 | 键 | 说明 |
|---|---|---|
| `server` | `http_addr`、`probe_addr`、`metrics_addr`、`read_timeout`、`write_timeout`、`idle_timeout`、`shutdown_timeout`、`max_body_bytes`、`trusted_proxies` | `trusted_proxies` 为 IP/CIDR 列表，空表示不信任 `X-Forwarded-For`/`X-Real-IP` |
| `log` | `level`、`format`、`service` | `format=json`（默认）或 `console` |
| `mysql` | `dsn`、`max_open_conns`、`max_idle_conns`、`conn_max_lifetime`、`conn_max_idle_time`、`slow_threshold` | DSN 必填，生产由环境变量注入 |
| `redis` | `addr`、`password`、`db`、`key_prefix` | 键前缀再拼 `:{env}` 形成实际前缀 |
| `auth` | `jwt_secret`、`issuer`、`audience`、`access_ttl`、`refresh_ttl`、`max_sessions_per_user`、`max_sessions_per_platform`、`login_lock_threshold`、`login_lock_window` | 默认值见下 |
| `ratelimit` | `enabled`、`login_per_minute`、`register_per_hour` | 仅登录/注册 IP 限流 |
| `cors` | `allowed_origins` | 列表，`*` 表示回显任意 Origin |
| `im` | `base_url`、`api_base_url`、`ws_url`、`admin_user_id`、`admin_secret`、`timeout`、`token_refresh_ahead`、`outbox_scan_interval`、`outbox_batch_size` | `base_url` 为空表示未接入 IM；启用时 outbox 扫描间隔与批量条数必须大于 0，`admin_secret` 仅环境变量注入 |

`etc/base.yaml` 关键默认值（原文一致）：

```yaml
server:
  http_addr: "0.0.0.0:18180"
  probe_addr: "0.0.0.0:18181"
  metrics_addr: "0.0.0.0:19191"
  read_timeout: 15s
  write_timeout: 30s
  idle_timeout: 60s
  shutdown_timeout: 15s
  max_body_bytes: 8388608
  trusted_proxies: []

auth:
  jwt_secret: ""                 # 必须由环境变量注入，长度 >= 16
  issuer: "goim-business"
  audience: "goim-business-api"
  access_ttl: 15m
  refresh_ttl: 720h              # 30 天
  max_sessions_per_user: 5
  max_sessions_per_platform: 3
  login_lock_threshold: 10
  login_lock_window: 15m

ratelimit:
  enabled: true
  login_per_minute: 5
  register_per_hour: 3

cors:
  allowed_origins: []            # `["*"]` 表示回显任意 Origin；dev 白名单见 etc/dev.yaml
```

`etc/dev.yaml` 提供本地 DSN、开发 JWT secret 与 `http://localhost:5173` 白名单；`etc/prod.yaml` 只覆盖日志级别、把 `dsn`/`redis.addr` 置空并清空白名单，密钥必须由环境变量注入。

`.env.example` 只列出密钥类覆盖项（`GOIM_BIZ_MYSQL__DSN`、`GOIM_BIZ_REDIS__ADDR`、`GOIM_BIZ_REDIS__PASSWORD`、`GOIM_BIZ_AUTH__JWT_SECRET`、`GOIM_BIZ_AUTH__COOKIE_SECURE`）。配置文件位置由启动参数 `-c`（或 `-config`）指定，`env` 取自文件内的 `env` 字段，不再使用 `GOIM_BIZ_ENV` / `GOIM_BIZ_CONFIG_DIR`。其中 `COOKIE_SECURE` 预留给后续 HttpOnly Cookie 方案，当前配置结构体尚未消费。

启动校验规则（✅）：

- `env` 只接受 `dev`、`staging`、`prod`。
- `server.http_addr/probe_addr/metrics_addr` 非空，`max_body_bytes > 0`，`trusted_proxies` 每项必须是合法 IP 或 CIDR。
- `mysql.dsn` 必填；`redis.addr`、`redis.key_prefix` 必填。
- `auth.jwt_secret` 长度 ≥ 16；`issuer/audience` 非空；`refresh_ttl > access_ttl`；`max_sessions_per_platform <= max_sessions_per_user`；`login_lock_threshold/login_lock_window > 0`。

后续规划（⏳）：`features` 等配置段尚未进入结构体；基于 `app_configs` 表 + Redis 的业务可变配置也未实现。`storage` 段已实现（endpoint/bucket 同时为空表示未启用，启动期校验地址、region、AK/SK、`presign_expire` 与 `multipart_presign_expire`）。密钥类（`mysql.dsn`、`redis.password`、`auth.jwt_secret`、`im.admin_secret`、对象存储 AK/SK）始终只允许环境变量/K8s Secret，仓库中留空。

### 4.3 依赖注入与项目分层（✅ 已实现）

**结论：手写构造函数注入（`internal/app/app.go` 的 `NewApp`），不引入 `uber/fx` 或 `google/wire`。**

`App` 作为组合根持有配置、logger、`*gorm.DB`、`*sql.DB`、Redis client、仓储、`TxManager`、`SessionCache`、`TokenIssuer`、`RateLimiter` 与 `AccountService`；`cmd/api` 负责加载配置、构造 `App`、启动 Server，`cmd/cron` 使用精简的 `NewCronApp`（仅 MySQL/Redis/goim/IMWorker），按 `robfig/cron/v3` 调度并用 Redis 分布式锁互斥，`App.Close()` 释放 MySQL/Redis。

分层规则（可作为 code review checklist）：

1. `handler` 只做：绑定/校验 DTO、取上下文、调 service、写响应；不出现 `*gorm.DB`。
2. `service` 只做业务编排与事务边界；不出现 `*gin.Context`。
3. `domain` 定义实体、值对象、领域策略与仓储端口；`service/ports` 定义缓存/事务等应用端口；实现在 `repository`。
4. `repository` 只做持久化；错误统一映射为领域错误（`ErrNotFound`/`ErrDuplicate`）。
5. 跨层使用 `internal/types` 的请求/响应契约与 `internal/domain` 的领域对象；禁止把 gorm model 直接序列化给前端。
6. 外部系统适配统一放在 `client`（goim）与 `pkg/storage/s3`（RustFS）；业务服务通过 `ports` 接口依赖适配器，不直接引用具体实现。

### 4.4 数据库迁移与 gorm 实践（✅ 已实现）

**结论：`golang-migrate/migrate` v4.18.1 + SQL 版本文件 + 独立 `cmd/migrate`，生产禁用 `AutoMigrate`。**

- 迁移文件：`migrations/000001_account_init.up.sql` / `.down.sql`，由 `migrations/embed.go` 的 `embed.FS` 打包进二进制。
- `cmd/migrate` 支持 `up`、`down`、`version` 三个子命令；自动把 gorm DSN 转成 `mysql://` URL 并补 `multiStatements=true`。
- 规则：
  - 只前进（forward-only）；`down` 仅用于本地回滚（当前 `down` 直接删除三张表）。
  - 一次迁移只做一件事；大表变更拆成“加列 → 回填 → 加约束”多次发布。
  - 禁止在同一次发布中“删列/改类型”与“代码切换”同时发生。
  - 回填脚本独立、可重入、带 batch 与进度日志。
  - 每个迁移在 staging 用生产规模样本演练。

gorm 实际配置（`internal/repository/db.go`）：

```go
db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{
    PrepareStmt:            true,
    SkipDefaultTransaction: true,
    TranslateError:         true, // 唯一键冲突 → gorm.ErrDuplicatedKey
    Logger:                 gormLog,
})
sqlDB.SetMaxOpenConns(cfg.MaxOpenConns)
sqlDB.SetMaxIdleConns(cfg.MaxIdleConns)
sqlDB.SetConnMaxLifetime(cfg.ConnMaxLifetime)
sqlDB.SetConnMaxIdleTime(cfg.ConnMaxIdleTime)
```

- gorm 日志级别为 `Warn`，只记录慢查询/错误，输出到 zap（`sql` 字段）。
- 事务在 service 层通过 `ports.TxManager.WithTx` 显式开启，事务放入 context，由 `repository.DBFromContext` 自动复用。
- 所有查询带 `WithContext(ctx)`；热点表禁止 `SELECT *`（后续列表/批量查询按需显式 `Select`）。
- 时间统一 UTC、`DATETIME(3)`；应用层使用 `internal/pkg/timex`（`Now` 返回 UTC）。
- 类型转换统一使用 `internal/pkg/convert`。
- 不使用 gorm hook 做远程调用。

### 4.5 接口鉴权方案（✅ 账号令牌与 IM token 已实现）

**结论：业务自建双令牌体系；IM token 由业务服务端兑换，客户端只用 `LoginWithToken`。**

#### 令牌设计（以当前代码为准）

| 令牌 | 形态 | 默认 TTL | 存储/传递 | 用途 | 状态 |
|---|---|---|---|---|---|
| access | JWT HS256，含 `sid/pid/did/roles` | 15 分钟（`auth.access_ttl`） | 客户端内存；`Authorization: Bearer` | 调业务 API | ✅ 已实现 |
| refresh | 32 字节安全随机数，Base64 RawURL 编码（不透明） | 30 天（`auth.refresh_ttl=720h`，固定过期，非滑动） | 响应体 `refreshToken`；刷新请求体字段；DB 存 SHA-256 hex | 换新 access/refresh | ✅ 已实现 |
| IM token | goim JWT，服务端按会话（sid）缓存 | 24h（goim 配置） | SDK TokenStore | WS/IM HTTP | ✅ 已实现 |

access claims（实际签发；`RegisteredClaims` 补 `iss/aud/sub/iat/exp/jti`）：

```json
{
  "iss": "goim-business",
  "aud": "goim-business-api",
  "sub": "123",
  "sid": "456",
  "pid": 5,
  "did": "web-abc",
  "roles": ["user"],
  "iat": 1763000000,
  "exp": 1763000900,
  "jti": "456-1763000000123456789"
}
```

> `sub`/`sid` 是数据库 BIGINT 主键的十进制字符串；`jti` 由 `sid + "-" + 纳秒时间戳` 生成。

鉴权中间件实际流程（`internal/middlewares/auth.go`）：

1. 读取 `Authorization: Bearer <token>`，缺失/空值 → `1002`。
2. `token.Issuer.Parse` 校验 HS256 签名、`iss`、`aud`、`exp`（强制要求过期时间），失败 → `2004`（过期）或 `1002`。
3. Redis `EXISTS {prefix}:sess:active:{sid}`：查询失败 → `9002`；标记不存在 → `1002`（登录态已失效）。
4. 将 `userID`、`sessionID`（int64）、`platform`、`deviceID` 注入 gin.Context；`sub/sid` 解析为 0 时返回 `1001`。

refresh 规则（✅ 已实现）：

- 只在 `account_sessions.refresh_hash` 存 `sha256(token)`，不存明文。
- **每次刷新都轮换**：同一事务内 `MarkRotated` 原子更新旧行 `rotated_at`，再插入新行并继承 `family_id`，`rotated_from=旧 sid`。
- **重放检测**：收到已轮换的旧 token（`rotated_at` 非空）或并发刷新中 `MarkRotated` 返回 false，立即 `RevokeFamily` 撤销该 `family_id` 下全部未撤销会话，并清理 Redis 活跃标记，返回 `2005`。
- 会话维度：`(user_id, device_id, platform)` 仅作为记录，不设唯一约束；策略 `max_sessions_per_user=5`、`max_sessions_per_platform=3`，超限按 `created_at` 从旧到新踢出（当前会话除外）。
- 登出 = 标记当前 session `revoked_at` + 删除 Redis 活跃标记；改密 = 更新哈希 + 撤销当前会话之外的全部会话并清标记。注销 = 撤销全部会话 + 清标记 + 进入注销中（冷却期后由 cron 物理清除）。
- `last_seen_at` 字段已建表但当前代码不更新（无活跃上报接口，⏳）。

**Cookie 方案**：原蓝图设想 Web 用 HttpOnly + Secure + SameSite=Lax Cookie；当前实现统一通过 JSON 响应体下发 `refreshToken`、请求体回传，Cookie 下发/读取未实现（⏳）。`X-Client-Platform` 只影响新会话的平台记录，不区分 refresh 的传递方式。

#### IM token 兑换（✅ 已实现）

**userID 约束：业务 userID 就是 IM userID，禁止再做映射或二次生成。** 注册落库后把 `account_users.id`（BIGINT）转字符串原样调用 `/user/user_register`；`/auth/get_user_token` 直接传该 userID；响应中的 IM 用户标识也用同一个 `userId`。

三个接口位于 `internal/handler/account/im.go`，全部要求业务 access token 鉴权：

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | `/biz-api/v1/im/token` | 平台取自 access token claims 的 `pid`，请求体为空；额外受 IP 限流 |
| GET | `/biz-api/v1/im/status` | 返回 IM 开通状态 |
| POST | `/biz-api/v1/im/retry` | 重新开通后返回与 status 相同的结构；额外受 IP 限流 |

`POST /im/token` 实际响应（`types.IMTokenResp`）：

```json
{
  "code": 0,
  "msg": "success",
  "data": {
    "userId": "123",
    "token": "eyJ...",
    "expireTimeSeconds": 86400,
    "apiBaseUrl": "https://im.example.com/api/v1",
    "wsUrl": "wss://im.example.com/ws",
    "platformId": 5
  }
}
```

`GET /im/status` 与 `POST /im/retry` 的 data（`types.IMStatusResp`）为 `{ "userId": "123", "status": 1, "syncedAt": "2026-11-16T10:00:00+08:00" }`；`status` 0 待开通 / 1 已开通 / 2 失败，未开通完成时 `syncedAt` 为 null。

关键实现：

- 平台只从 access token claims 读取，不接受客户端改写；非法平台（<1、10、>11）返回 `1001`。
- 兑换前校验账号可登录（冻结 `2003`、其他 `1002`）、IM 已配置（未配置 `9002`）、`im_status=1`（未就绪 `9002`）。
- Redis 缓存键 `{prefix}:im:token:{userID}:sid:{sid}`（带 userID 便于按用户排查，隔离维度仍是 sid），value 为 `{"token":"...","expireAt":unix秒}`；TTL = 剩余有效期 - 10 分钟，剩余不足 10 分钟时不写缓存但仍返回。
- 缓存命中直接返回；Redis 读失败只记日志并继续向 IM 兑换（fail-open），写失败只记日志。
- 兑换失败返回 `9002`；admin token 由 goim 客户端内部加锁缓存，并提前 `im.token_refresh_ahead` 刷新。
- `/im/token`、`/im/retry` 受 IP 固定窗口限流（默认 30 次/分钟，`ratelimit.im_token_per_minute`，<=0 关闭），超限 `1029`。
- **必须按会话（sid）缓存 IM token**：同一用户在同一平台可能同时在线多个会话（多标签页/多设备/多端重登），
  各会话持有互相独立的 IM token；按 `(userID, platformID)` 缓存会让后登录的会话覆盖先登录的会话。
- 用户发起的 IM 调用（好友、群组、群成员查询）统一用「当前业务会话对应的 IM token」，见 §8.8；无会话时直接失败，不回退 admin token。
- goim 所有请求必须带 `operationID` 头（否则 1001），必须用 `token` 头而非 `Authorization`；secret 仅存在环境变量。
- 客户端 SDK 配 `TokenProvider`：IM token 临近过期时回调业务 `/im/token`，拿新 token 后 `UpdateToken`/刷新。
- 业务不自行签发 goim JWT，避免与 goim 的 `issuer`/多租户改造冲突。

#### 平台 ID 约定（✅ 服务端解析与 IM token 下发已实现）

| 客户端 | platformID |
|---|---|
| iOS | 1 |
| Android | 2 |
| Windows | 3 |
| macOS | 4 |
| Web | 5 |
| HarmonyOS | 11 |

`internal/pkg/httpx/platform.go` 读取 `X-Client-Platform`（大小写不敏感），支持 `ios/android/windows|win/macos|mac|osx/web|browser/harmony|harmonyos` 以及数字编码；缺省为 Web(5)，非法值返回 `1001`。平台值在注册/登录时写入会话与 access JWT，后续不允许客户端改写会话平台。设备标识与版本分别由 `httpx/client_meta.go` 的 `DeviceIDFrom`（`X-Device-Id` 必填、1-64 字符）与 `ClientVersionFrom`（`X-Client-Version` 可选、≤32 字符）解析；`User-Agent` 直接取标准请求头。

### 4.6 参数校验与统一错误码（✅ 已实现）

**结论：`go-playground/validator/v10` v10.23.0 + DTO `binding` 标签 + 集中错误码注册表。**

- 请求 DTO 位于 `internal/types/account.go`，不直接绑定 model；`httpx.BindJSON` 调用 `ShouldBindJSON`，失败统一转 `1001`，并在 `data` 中返回字段级明细（Go 结构体字段名 → 校验 tag，例如 `LoginName: required`）。
- 领域值对象负责业务校验：登录名去空格转小写后必须匹配 `^[a-z0-9_]{3,64}$`；密码 8–64 字节且同时包含字母与数字；昵称去空格，空则回退登录名，最长 64 字符；`deviceId` 非空。
- 业务错误统一 `*errcode.Error{Code, Message, Details}`；handler 用 `response.Abort/Error` 输出。
- **响应 HTTP 状态码恒为 200**（`response.OK`/`Error` 都写 `http.StatusOK`），前端统一按 body 的 `code` 判断；唯一例外是 CORS 预检返回 204。原蓝图“400/401/403/404/409/429 语义化状态码”未实现（⏳）。
- 未注册路由由 `NoRoute` 返回 HTTP 200 + `1004`（“接口不存在”）。

当前错误码枚举（`internal/pkg/errcode/errcode.go`，已实现）：

| 段 | 码 | 含义 |
|---|---|---|
| 成功 | 0 | 成功 |
| 通用 | 1001 / 1002 / 1003 / 1004 / 1005 / 1029 | 参数错误 / 未认证 / 无权限 / 不存在 / 冲突 / 限流 |
| 账号 | 2001 / 2002 / 2003 / 2004 / 2005 / 2006 | 账号已存在 / 凭证错误 / 账号冻结 / access 过期 / refresh 重放 / 会话超限 |
| 内部 | 9001 / 9002 | 内部错误 / 依赖不可用 |

说明：`1003`、`1005`、`2006` 已定义但当前链路未使用（会话超限通过踢出实现，不报错）。资料、设备、文件、配置域**复用通用错误码**（`1001` 参数、`1003` 越权、`1004` 不存在、`1005` 冲突、`1029` 限流、`9002` 依赖不可用），不另设 `3001+/4001+` 号段；`6001+`（管理端）与 `9003`（B 档占位）未启用。

### 4.7 请求链路追踪与日志规范（✅ 已实现基础；trace/OTel ⏳）

**结论：首版用 `request_id + operationID` 打通业务与 goim；OTel 全链路后置。**

- `RequestID` 中间件读取 `X-Request-ID`，兼容 SDK 的 `operationID`；为空或长度 >128 时用 UUIDv7 生成，并回写响应头 `X-Request-ID`。
- 调 goim 时同时带 `X-Request-ID` 与 `operationID`（goim 日志按 operationID 串联）——✅ 已实现（`internal/client/goim`）。
- 跨服务透传 W3C `traceparent`（若未来接 OTel collector）——⏳ 未实现。
- 日志：zap JSON（`format=json`），固定字段 `service`、`env`、`version`；访问日志字段为 `request_id`、`user_id`、`method`、`route`、`status`、`error_code`、`latency_ms`、`client_ip`。正常请求以 Debug 级别记录；`status >= 500` 或 `error_code >= 9000` 以 Error 级别记录。
- 每个请求只打一条访问日志（`AccessLog` 中间件）；service 只记录决策点/外部依赖失败，不重复打印访问日志。
- 禁止记录：密码、refresh/access token、IM token、admin secret、完整身份证/手机号；token 只记 `sid`/`jti`。
- `panic` 由 Recovery 捕获，日志包含 `panic`、`request_id`、`route`、堆栈（**最多 15 行**），返回 HTTP 200 + `9001`。
- gorm 慢查询（>200ms，`mysql.slow_threshold`）单独走 Warn 日志，带 SQL 摘要。
- 采样策略（debug/info 全量、健康检查降级）尚未配置（⏳）。

### 4.8 限流与防刷（✅ 登录/注册/IM token IP 限流；其余 ⏳）

**结论：当前实现为 Redis 固定窗口计数（INCR + EXPIRE），按 IP 维度；不是滑动窗口。**

| 场景 | 当前维度 | 默认限额 | 失败策略 | 状态 |
|---|---|---|---|---|
| 登录 | IP | 5 次/分钟（`ratelimit.login_per_minute`） | 失败关闭：Redis 异常返回 `9002` | ✅ |
| 注册 | IP | 3 次/小时（`ratelimit.register_per_hour`） | 失败关闭：Redis 异常返回 `9002` | ✅ |
| IM token 兑换/重试 | IP | 30 次/分钟（`ratelimit.im_token_per_minute`，<=0 关闭） | 失败关闭：Redis 异常返回 `9002` | ✅ |
| 登录失败锁定 | 账号（loginName 归一化） | 连续失败 10 次，窗口 15 分钟（`auth.login_lock_*`） | 达到阈值返回 `1029`；登录成功清零 | ✅ |
| 刷新令牌 | session | 30 次/小时 | — | ⏳ |
| 发验证码 | 账号 + IP | 1 次/60s、5 次/天 | — | ⏳ |
| 业务 API 读 | user | 300 次/分 | — | ⏳ |
| 上传签名 | user | 20 次/分 | — | ⏳ |
| 管理端 | admin + IP | 60 次/分 | — | ⏳ |

限流实现要点：

- Redis 键：`{key_prefix}:{env}:rl:{scope}:{key}`；登录失败键：`{key_prefix}:{env}:login:fail:{loginName}`。
- 超限时回写 `Retry-After`（剩余 TTL 秒数）并返回 `1029`。
- `ratelimit.enabled=false` 或限额 ≤0 时直接放行。
- 限流键带环境前缀，避免多环境共用 Redis 时互相影响。

尚未实现（⏳）：图形验证码、`Idempotency-Key`、请求体大小以外的 URL/查询长度限制与 Content-Type 校验、上传 MIME/扩展名校验、管理端 IP allowlist、高危操作二次确认与审计。

### 4.9 接口文档（✅ 最小 OpenAPI 已落地）

**结论：原计划 OpenAPI 3 设计先行（`api/openapi.yaml`）+ `oapi-codegen` 生成 gin 路由与 DTO。**

当前已在 `api/openapi.yaml` 落地账号域 7 个接口、IM 域 3 个接口、资料域 4 个 operation（3 条路径）、设备域 2 个接口与客户端配置 2 个接口的 OpenAPI 3.0.3 契约（路由、DTO、统一响应、错误码与鉴权均按现有实现描述），并由 `api/openapi_test.go` 做守护测试；仍不引入 Swagger UI 与代码生成，`go.mod` 也没有 `oapi-codegen`/`kin-openapi` 依赖。后续全量契约的落地流程保持不变：

1. 先改 `api/openapi.yaml`，PR 中评审契约；只写已实现 operation。
2. `go generate ./...` 重新生成 handler 绑定代码。
3. handler 实现生成接口；B/C 档不生成路由。
4. CI 校验生成物无 diff。
5. 非生产环境挂 Swagger UI；生产关闭。

### 4.10 单元测试与本地依赖编排（✅ 单测/本地 compose；集成测试 ⏳）

**结论：`testify` v1.10.0 + `miniredis/v2` v2.40.0 做单元测试；`docker compose` 编排本地 MySQL/Redis。**

测试分层（实际）：

| 层 | 方式 | 当前状态 |
|---|---|---|
| 配置/工具/缓存 | 表驱动单测，`miniredis` 模拟 Redis | ✅ 已有测试 |
| domain/service | 手写 fake repository/cache 的单测 | ✅ 已有 `service_test.go` |
| handler | `httptest` + gin engine | ✅ 账号/资料/设备/配置/文件 |
| repository 集成 | `testcontainers-go` + 真实 MySQL + migrations | ⏳ 未引入依赖 |
| 端到端 | compose + 真实 im-api 冒烟 | ⏳ 未实现 |

约定：

- 覆盖率目标只卡“新增代码 ≥ 60%”，核心是鉴权、令牌轮换、限流。
- 时间、随机数通过接口/函数注入，保证可断言。
- 集成测试禁止依赖开发者本机中间件；统一 `docker compose -f deploy/compose.dev.yaml up -d`（当前只有 MySQL/Redis，RustFS/goim 由各自仓库启动）。

本地编排（`deploy/compose.dev.yaml`，✅）：

```yaml
services:
  mysql:
    image: mysql:8.4
    environment:
      MYSQL_DATABASE: goim_business
      MYSQL_ROOT_PASSWORD: devpass
    ports: ["3306:3306"]
    command: ["--character-set-server=utf8mb4", "--collation-server=utf8mb4_0900_ai_ci"]
    healthcheck: { test: ["CMD", "mysqladmin", "ping", "-h", "127.0.0.1", "-udevpass", "-pdevpass"], interval: 5s, timeout: 3s, retries: 20 }
  redis:
    image: redis:7-alpine
    ports: ["6379:6379"]
    healthcheck: { test: ["CMD", "redis-cli", "ping"], interval: 5s, timeout: 3s, retries: 10 }
```

### 4.11 构建、CI 与容器化部署（✅ 已实现基础流水线；镜像扫描/发布 ⏳）

**构建（Makefile）**：

- `make build` = `build-api` + `build-migrate` + `build-cron`，产出 `bin/api`、`bin/migrate`、`bin/cron`；在 Windows 下自动追加 `.exe`。
- 三个二进制均使用 `CGO_ENABLED=0`、`-trimpath`、`-ldflags "-s -w"`；`api` 与 `cron` 额外注入 `-X main.version=$(VERSION)`。
- 三个二进制均支持 `-c` / `-config` 指定配置文件（同目录的 `base.yaml` 作为基线，`env` 由文件内 `env` 字段声明），默认 `etc/dev.yaml`。
- 运行类目标：`run`、`run-cron`、`start`（构建后后台启动 api 与 cron，pid 写入 `bin/`、日志写入 `logs/`）、`stop`、`clean`（先停止再删除 `bin/` 与 `logs/`）；`CONFIG` 变量可覆盖配置文件，如 `make start CONFIG=etc/prod.yaml`。
- 其他目标：`tidy`、`test`（`go test ./...`）、`vet`（`go vet ./...`）、`migrate-up`、`migrate-down`、`compose-up`、`compose-down`、`image`。

**Dockerfile（✅）**：`golang:1.24-alpine` 构建，产出 `/out/api`、`/out/migrate`、`/out/cron`；运行阶段基于 `gcr.io/distroless/static-debian12:nonroot`，复制 `etc/` 到 `/app/etc`，配置文件由启动参数指定（如 `/app/api -c /app/etc/prod.yaml`，默认读取工作目录下的 `etc/dev.yaml`），非 root 运行，暴露 18180/18181/19191，入口 `/app/api`。cron 进程复用同一镜像，部署时覆盖 command 为 `/app/cron -c /app/etc/prod.yaml`。

**CI（`.github/workflows/ci.yml`，✅）**：在 push 到 main/master 与 PR 时触发，使用 Go 1.24，依次执行 `go mod download`、`go build ./...`、`go vet ./...`、`go test -race ./...`。

尚未实现（⏳）：golangci-lint、OpenAPI diff、testcontainers 集成 job、镜像构建/推送、trivy 扫描、staging 部署、迁移 Job、冒烟与回滚流水线。

### 4.12 优雅启停与健康检查（✅ 基础实现；部分门禁 ⏳）

**结论：`run.Group` + `signal.NotifyContext` 风格信号处理 + 三 Server 协同关闭。**

当前行为：

1. 收到 `SIGINT`/`SIGTERM`（或任一 Server 异常退出）触发中断。
2. 对 API/Probe/Metrics 三个 `http.Server` 并发调用 `Shutdown`，超时取 `server.shutdown_timeout`（默认 15s）。
3. `App.Close()` 关闭 Redis 与 MySQL 连接，日志 flush。

健康检查：

| 端点 | 端口 | 语义 | 当前内容 |
|---|---|---|---|
| `GET /healthz` | 18181 | liveness | 直接返回 `ok` |
| `GET /readyz` | 18181 | readiness | MySQL `Ping` + Redis `Ping`，任一失败返回 503 |
| `GET /metrics` | 19191 | 指标 | `promhttp.Handler()` |

尚未实现（⏳）：`pre_stop_delay`、readyz 中的迁移版本匹配、独立 worker 的停机等待、goim 可用性指标与降级逻辑。

### 4.13 Prometheus 指标落地（✅ 基础指标；业务指标 ⏳）

**结论：`prometheus/client_golang` v1.20.5 + 手工注册（`sync.Once`），独立端口暴露。**

| 指标 | 类型 | 标签 | 状态 |
|---|---|---|---|
| `goim_business_http_requests_total` | Counter | `method`、`route`、`status` | ✅ |
| `goim_business_http_request_duration_seconds` | Histogram | `method`、`route` | ✅ |
| `http_in_flight_requests`、请求/响应大小 | Gauge/Histogram | — | ⏳ |
| `db_pool_*` | Gauge/Histogram | — | ⏳ |
| `redis_command_duration_seconds` | Histogram | `cmd` | ⏳ |
| `auth_login_total`、`auth_refresh_total` | Counter | `result`、`platform` | ⏳ |
| `im_token_issue_total`、`goim_dependency_duration_seconds` | Counter/Histogram | `result`、`api` | ⏳ |
| `outbox_events_total`、`outbox_pending` | Counter/Gauge | `topic` | ⏳ |
| `file_presign_total` | Counter | `purpose`、`result` | ⏳ |

规则：`route` 用 `c.FullPath()`，404 归为 `unmatched`；禁止把 userID/deviceID/IP 放进标签；Histogram 使用默认桶。Grafana 看板与告警规则尚未落地（⏳）。

### 4.14 消息队列 / 异步任务的必要性判断（✅ IM 开通补偿已实现；通用事件表 ⏳）

**结论：首版不引入 Kafka；用 MySQL 事务性 Outbox + 独立 cron 进程补偿。**

判断依据：

- 业务的异步需求只有四类：IM 用户开通/资料同步、审计异步落库、文件清理、通知生成。全部是低频、可重试、允许秒级延迟。
- goim 已有 Kafka，但那是消息扇出通道，业务服务接入会引入消费组、offset、运维与重复消费治理，收益不足。
- Redis Stream/asynq 也可行，但关键链路（账号创建 → IM 开通）需要“与业务事务同生共死”，MySQL outbox 最稳。

通用事件表（✅ 已创建，`migrations/000002_common_outbox_events`，不属于任何业务域）：

```sql
CREATE TABLE outbox_events (
  id            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  user_id       BIGINT UNSIGNED NOT NULL,
  action        VARCHAR(32)  NOT NULL,
  payload       TEXT         NOT NULL DEFAULT (''),
  status        TINYINT      NOT NULL DEFAULT 0, -- 0待处理 1已完成 2失败待重试
  attempts      INT          NOT NULL DEFAULT 0,
  next_retry_at DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  last_error    VARCHAR(512) NOT NULL DEFAULT '',
  created_at    DATETIME(3)  NOT NULL,
  updated_at    DATETIME(3)  NOT NULL,
  KEY idx_status_next_retry (status, next_retry_at),
  KEY idx_user_action (user_id, action)
);
```

当前已落地的实现：注册事务内写入 `provision_im`，资料更新事务内写入 `profile_sync`；两条任务均由 `internal/job/im` 的 worker 处理。同步成功标记 `status=1`，失败标记 `status=2` 并按 `next_retry_at = now + 2^attempts 分钟` 退避（上限 1 小时，attempts 从 1 起算）；`profile_sync` 在用户 IM 状态未 Ready 时同样进入退避重试，等开通完成后再同步。`cmd/cron` 通过 `internal/cron` 的 `Scheduler` 注册任务，底层使用 `robfig/cron/v3`；IM outbox 任务的表达式为 `@every im.outbox_scan_interval`（默认 60s），每轮先抢名为 `im_outbox` 的 Redis 锁（TTL 5 分钟，抢不到说明其他实例在跑，直接跳过），再扫描一批（`im.outbox_batch_size`，默认 20）`next_retry_at <= now` 的记录；provision 任务对已 Ready 的用户直接标记完成，不再调用 goim。

新增定时任务只需实现 `cron.Job`（`Name` / `Spec` / `Timeout` / `Run`）并在 `cmd/cron` 注册；锁键自动为 `{redis.key_prefix}:{env}:cron:{name}`，不同任务使用不同锁，不会相互阻塞。`Timeout` 必须小于锁 TTL（当前 5 分钟）。

通用 `outbox_events` 已落地（000002）；后续可扩展 `topic`/`aggregate_id` 字段以承载更多 action，并计划用 `SELECT ... FOR UPDATE SKIP LOCKED` 批量取任务、超过阈值进死信状态并告警。worker 已完全独立：实现位于 `internal/job/im`（`Worker.Provision/SyncProfile/Settle/RunDue`），`Settle` 以 `(userID, action, cause)` 统一落定开通与资料同步任务，账号域只依赖 `ports.IMProvisioner` 接口（与 `ports.IMClient` 同置于 `internal/service/ports/im.go`）；goim 侧新增 `/user/update_user_info` 同步（admin token），头像 key 由 `storage.public_endpoint + bucket` 解析为稳定公开 URL 后作为 faceURL 下发（已是 http(s) 地址时原样使用）。outbox 的端口与类型（`OutboxEntry`、状态常量、`OutboxRepository`）定义在 `internal/service/ports/outbox.go`，表模型与实现在 `internal/model/outbox.go`、`internal/repository/outbox`，domain 只保留用户、凭证、会话三个聚合的仓储。`cmd/cron` 使用 `NewCronApp` 精简装配（不构建 HTTP、令牌、限流组件），并以 Redis 分布式锁保证多实例下同一时刻只有一个补偿任务在运行。

升级路径：当出现跨团队消费、峰值 >1000 TPS 或需要多订阅方时，再把 outbox 投递到 Kafka；业务代码只需替换 dispatcher。

### 4.15 对象存储选型（✅ 已实现）

**结论：复用现有 RustFS（S3 兼容），业务资产独立 bucket；AWS SDK v2 直接预签名，不经过 goim。**

- 聊天资源（图片、语音、视频、文件）统一走业务侧 `purpose=chat_image` / `purpose=chat_file`，不再使用 goim `/third/*`；上传时必须绑定 `conversationId`，对象为私有 key，仅单聊双方或当前群成员可换取短时 GET URL。
- 业务资产（首版头像，聊天图片、聊天文件、后续反馈截图、后台素材）走 `goim-business` 自己的 bucket `goim-business`；仅头像放在 `public/avatar/` 公开命名空间，聊天资源与附件均使用私有用途前缀（`chat_image/`、`chat_file/`、`attachment/`）。
- 流程：`POST /files/presign` 返回 PUT URL（15 分钟）→ 客户端直传 → `POST /files/complete` 后服务端 `HeadObject` 校验大小/类型 → 落 `file_objects` → 头像直接使用 complete 返回的稳定公开 `url`；聊天资源与附件在渲染/下载前调用 `GET /files/{id}/url` 现签，聊天资源按会话成员鉴权。
- 安全：附件与聊天资源保持私有桶；仅 `public/` 命名空间由 bucket policy 或 Nginx 开放匿名 GET，其他前缀一律只允许预签名访问；公开与否由 `purpose` 在服务端固定映射，客户端不能指定；AccessKey/SecretKey 只在环境变量；预签名锁 Content-Type 与大小；对象 key 统一由 `domain.BuildObjectKey` 生成，禁止客户端指定任意 key；文件名不参与路径；聊天资源每次访问均校验会话成员，已发出的短时 URL 最长存活 15 分钟。
- 清理：定时任务删除 `status=pending` 超 24h 的孤儿对象；软删文件延迟 7 天物理删除。
- CDN 后置：先由 Nginx 反代 RustFS；量起来后再上 CDN + 签名回源。

已落地部分（✅）：`storage` 配置段（`etc/base.yaml`，密钥走 `GOIM_BIZ_STORAGE__SECRET_KEY`）、AWS SDK v2 依赖与 `internal/pkg/storage/s3` 适配层、`file_objects` 元数据表（migration `000005`、`000006` 增加会话绑定），文件 HTTP 接口与清理任务均已注册。

### 4.16 推送通道选型（⏳ 规划中，不实现）

**结论：聊天离线推送沿用 `im-push`；业务侧首版不接入任何厂商推送。**

- `im-push` 已实现 GeTui / FCM / JPush，配置 `OfflinePush.Enable` 切换，无需新代码。
- 首版启用 **JPush**：一套 SDK 覆盖 iOS/Android/鸿蒙，接入最快；海外或需要 FCM 原生能力时再切/并存。
- 设备 token 注册：业务 `devices` 表存 token，同时调用 goim `/user/set_user_client_config` 写 `push_token_<PlatformName>`。
- 业务通知（账号安全、公告、审批提醒）首版**只给契约（B 档）**，不做投递；转正时写 `notifications` 表 + 通过 `/msg/send_business_notification` 投递到 IM 会话。
- 后置条件：当“离线用户必须收到业务通知”成为硬需求时，再在 worker 中接 JPush/FCM，并做去重、折叠、免打扰时段。
- 桌面端在线靠 WebSocket，离线通知后置（Windows 通知中心/系统托盘由客户端实现）。

---

## 5. 代码结构

### 5.1 当前代码结构（✅ 已实现，2~3 层）

```
goim-business/
├── cmd/
│   ├── api/main.go                 # API 进程：配置→logger→App→api/probe/metrics 三 Server
│   └── migrate/main.go             # 迁移入口：up/down/version
├── etc/
│   ├── base.yaml                   # 全环境默认配置
│   ├── dev.yaml                    # 本地差异（DSN/JWT secret/CORS）
│   └── prod.yaml                   # 生产差异（密钥留空，由环境变量注入）
├── migrations/
│   ├── README.md                   # 迁移命名与编写约定、版本索引
│   ├── 000001_account_init.up.sql  # account_users / account_credentials / account_sessions
│   ├── 000001_account_init.down.sql
│   ├── 000002_common_outbox_events.up.sql # 通用 outbox 任务表（+ down）
│   ├── 000003_account_devices.up.sql # 设备登记表（+ down）
│   ├── 000004_account_client_configs.up.sql  # 客户端配置表（+ down）
│   ├── 000005_file_objects.up.sql  # 文件对象元数据表（+ down）
│   ├── 000006_file_conversation.up.sql  # 聊天资源绑定会话（+ down）
│   ├── 000007_friend_relations.up.sql   # 好友业务扩展表（备注/留痕，+ down）
│   ├── 000008_friend_blacks.up.sql      # 黑名单业务扩展表（留痕，+ down）
│   └── embed.go                    # embed.FS
├── api/
│   ├── openapi.yaml                # 账号/IM/资料/设备/配置/文件 OpenAPI 3.0.3 契约
│   └── openapi_test.go             # 契约守护测试
├── internal/
│   ├── app/app.go                  # 手写组合根 NewApp / Close
│   ├── cache/session_cache.go      # Redis 会话活跃标记 + 登录失败计数
│   ├── config/
│   │   ├── config.go               # 配置结构体、加载、强校验
│   │   └── config_test.go
│   ├── cron/scheduler.go           # 定时任务注册：@every 调度 + 按任务名分布式锁
│   ├── domain/account/             # 实体、值对象、策略、错误、聚合仓储端口
│   │   ├── user.go
│   │   ├── credential.go
│   │   ├── device.go               # 设备登记实体与校验
│   │   ├── session.go
│   │   ├── repository.go
│   │   ├── policy.go
│   │   ├── value_object.go
│   │   └── errors.go
│   ├── domain/clientconfig/        # 客户端配置实体与仓储端口
│   ├── domain/friend/              # 好友/黑名单业务扩展实体与仓储端口
│   ├── handler/
│   │   ├── routes.go               # gin.New + 全局中间件 + /biz-api/v1
│   │   ├── account/
│   │   │   ├── routes.go           # 账号、IM、资料与设备路由注册
│   │   │   ├── account.go          # 7 个账号 handler
│   │   │   ├── im.go               # 3 个 IM 凭证 handler
│   │   │   ├── profile.go          # 4 个资料 handler
│   │   │   └── device.go           # 2 个设备 handler（列表/移除）
│   │   └── clientconfig/           # 客户端配置 handler 与路由
│   ├── middlewares/
│   │   ├── auth.go                 # Bearer access JWT + Redis 活跃标记
│   │   ├── context.go              # gin.Context 键与读取函数
│   │   ├── cors.go
│   │   ├── logger.go               # AccessLog
│   │   ├── metrics.go              # Prometheus + MetricsHandler
│   │   ├── ratelimit.go            # 登录/注册 IP 限流
│   │   ├── recovery.go             # panic 捕获，堆栈截断 15 行
│   │   └── requestid.go            # X-Request-ID / operationID / UUIDv7
│   ├── job/im/                     # ✅ IM 开通与 outbox 补偿 worker
│   ├── model/account.go            # gorm 持久化记录（account_* 表）
│   ├── model/clientconfig.go       # client_configs 表模型
│   ├── model/friend.go             # friend_relations / friend_blacks 扩展表模型
│   ├── model/outbox.go             # outbox_events 表模型（通用，不属于业务域）
│   ├── pkg/                        # 无业务语义基础设施
│   │   ├── convert/                # 类型转换
│   │   ├── errcode/                # 错误码注册表
│   │   ├── hashx/                  # SHA-256 等
│   │   ├── httpx/                  # BindJSON、X-Client-Platform / X-Device-Id / X-Client-Version 解析
│   │   ├── idgen/                  # UUIDv7
│   │   ├── lock/                   # 分布式锁接口
│   │   │   └── redis/              # Redis 锁实现（带 TTL 与重试策略）
│   │   ├── logger/                 # zap 构造与 Logger 接口
│   │   ├── password/               # argon2id
│   │   ├── randx/                  # 安全随机数
│   │   ├── ratelimit/              # Redis 固定窗口
│   │   ├── response/               # {code,msg,data}
│   │   ├── run/                    # actor runner（优雅关闭）
│   │   ├── text/                   # 截断
│   │   ├── timex/                  # UTC 时间
│   │   └── token/                  # access JWT + opaque refresh
│   ├── repository/
│   │   ├── db.go                   # gorm 连接/连接池/Ping
│   │   ├── tx.go                   # TxManager + DBFromContext
│   │   ├── account/                # user/credential/session/device 仓储实现
│   │   ├── clientconfig/           # client_configs 仓储实现
│   │   ├── friend/                 # 好友/黑名单业务扩展表仓储实现（不含关系镜像）
│   │   └── outbox/                 # outbox_events 仓储实现（通用）
│   ├── service/
│   │   ├── account/                # 注册/登录/刷新/会话/改密/资料/设备 + 单测
│   │   ├── clientconfig/           # 配置读取、默认值回退与 ETag + 单测
│   │   └── ports/                  # 基础设施端口：session/login/tx/im/outbox 按用途分文件
│   └── types/                      # account.go / clientconfig.go 请求与响应契约
├── deploy/compose.dev.yaml         # MySQL 8.4 + Redis 7
├── docs/DEVELOPMENT.md             # 本文
├── .github/workflows/ci.yml
├── Dockerfile
├── Makefile
├── go.mod / go.sum
└── .env.example
```

> 注意：仓库中不存在 `configs/`、`internal/usecase`、`internal/middleware`（实际目录名是 `internal/middlewares`）、`internal/client`、`test/integration`。这些属于后续蓝图（见 §5.3）。

### 5.2 一次完整请求的中间件处理链（✅）

以 `POST /biz-api/v1/account/login` 为例：

1. `gin.New()`（不启用 gin 默认 Logger/Recovery），`SetTrustedProxies(server.trusted_proxies)`。
2. `Recovery`：注册 defer，捕获 panic 并记录截断堆栈。
3. `RequestID`：读取 `X-Request-ID`/`operationID` 或生成 UUIDv7，写入 context 与响应头。
4. `AccessLog`：开始计时，请求结束后输出一条访问日志。
5. `Metrics`：开始计时，结束后累加 requests counter 与 duration histogram。
6. `CORS`：按白名单回显 Origin；OPTIONS 直接 204。
7. `MaxBytesReader`：按 `server.max_body_bytes` 限制请求体。
8. 进入 `/biz-api/v1/account` 组，命中 `RateLimit.Login()`：以 `c.ClientIP()` 为键做 Redis 固定窗口计数；失败关闭。
9. `httpx.BindJSON` 绑定 `types.LoginRequest`（`loginName/password`）；`httpx.PlatformFrom` 解析 `X-Client-Platform`（缺省 Web），`httpx.DeviceIDFrom` 解析必填的 `X-Device-Id`，`httpx.ClientVersionFrom` 解析可选的 `X-Client-Version`，并补充标准 `User-Agent`、`IP`。
10. `AccountService.Login`：读取登录失败计数 → 查用户/凭证 → argon2id 校验 → 清零失败计数 → 事务内更新 `last_login_at`、创建会话并 upsert `account_devices`（设备随登录自动登记）→ 会话上限踢出 → 签发 access/refresh → 写 Redis 活跃标记。
11. `response.OK` 输出 HTTP 200 + `{code:0,msg:"success",data:{user,token,refreshToken,refreshExpiresIn,sessionId,platform}}`；请求返回时由 Metrics 与 AccessLog 收尾。

认证请求（如 `POST /biz-api/v1/account/logout`）在路由组内额外经过 `Authenticator`：验签 → 校验 Redis `sess:active:{sid}` → 注入用户/会话上下文。

### 5.3 目标目录结构（蓝图，⏳ 未落地部分）

```
goim-business/
├── cmd/{api,migrate,cron}/         # cron 为定时任务进程，与 API 分开部署
├── etc/{base,dev,staging,prod}.yaml
├── api/openapi.yaml                # ✅ 账号域契约事实源
├── migrations/
├── internal/
│   ├── app/
│   ├── config/
│   ├── domain/{account,file,clientconfig}/   # account 含 profile/device（✅）；clientconfig ✅；file ✅
│   ├── handler/{account,clientconfig,file,notification,admin,internal}/   # account/clientconfig/file ✅
│   ├── middlewares/                # 现有目录；未来增加 adminauth.go、idempotency.go
│   ├── service/{account,clientconfig,file,notification,admin}/   # account 含 im_outbox.go、profile.go、device.go（✅）；clientconfig ✅；file ✅
│   ├── repository/{account,clientconfig,file,notification,audit}/   # account 含 device.go、outbox 在独立包（✅）；clientconfig/file ✅
│   ├── client/{goim}/              # ✅ goim HTTP 客户端
│   ├── adapter/{im}/               # ✅ 把 goim 适配为账号/文件端口（含群成员缓存）
│   ├── pkg/storage/s3/             # ✅ RustFS/S3 预签名与对象操作
│   ├── job/{im,file_cleanup,scheduler}/  # ✅ im、file_cleanup；scheduler ⏳
│   ├── model/、types/、pkg/
├── deploy/{compose.dev.yaml,k8s/}   # ⏳ k8s
├── test/{integration,e2e}/          # ⏳
├── Dockerfile、Makefile、go.mod
└── README.md
```

约定：

- 每个业务域在 handler/service/domain/repository 下同名子包，禁止跨域直接 import service。
- `internal/client/goim` 是唯一允许出现 `operationID`/`token` 头的地方。
- `pkg/` 只放无业务语义的基础设施；出现业务名词即下沉到 service/domain。

---

## 6. 核心依赖清单（以 `go.mod` 为准）

| 依赖 | 版本 | 用途 | 状态 |
|---|---|---|---|
| `github.com/gin-gonic/gin` | v1.10.0 | HTTP 框架 | ✅ |
| `gorm.io/gorm` | v1.25.12 | ORM | ✅ |
| `gorm.io/driver/mysql` | v1.5.7 | MySQL 驱动 | ✅ |
| `github.com/redis/go-redis/v9` | v9.7.0 | Redis | ✅ |
| `github.com/spf13/viper` | v1.19.0 | 配置 | ✅ |
| `github.com/go-playground/validator/v10` | v10.23.0 | 校验 | ✅ |
| `go.uber.org/zap` | v1.27.0 | 日志 | ✅ |
| `github.com/prometheus/client_golang` | v1.20.5 | 指标 | ✅ |
| `github.com/golang-migrate/migrate/v4` | v4.18.1 | 迁移 | ✅ |
| `github.com/golang-jwt/jwt/v5` | v5.2.1 | access token | ✅ |
| `golang.org/x/crypto` | v0.31.0 | argon2id | ✅ |
| `github.com/google/uuid` | v1.6.0 | UUIDv7 | ✅ |
| `github.com/stretchr/testify` | v1.10.0 | 断言 | ✅ |
| `github.com/alicebob/miniredis/v2` | v2.40.0 | Redis 单测 | ✅ |
| `github.com/oapi-codegen/oapi-codegen/v2` | — | OpenAPI 代码生成 | ⏳ 未引入 |
| `github.com/getkin/kin-openapi` | — | 契约校验 | ⏳ 未引入 |
| `github.com/aws/aws-sdk-go-v2/service/s3` | — | RustFS 预签名 | ✅ 已引入 |
| `github.com/testcontainers/testcontainers-go` | — | 集成测试 | ⏳ 未引入 |
| `go.uber.org/mock` | — | mock 生成 | ⏳ 未引入 |
| `github.com/golangci/golangci-lint` | — | 静态检查 | ⏳ 未接入 CI |

不引入：`uber/fx`、`wire`、`ent`、`sqlx`、消息队列客户端（首版）、服务网格 SDK。时间/转换工具已内置为 `internal/pkg/timex`、`internal/pkg/convert`，不依赖外部 goim 仓库的 `pkg/utils`。

---

## 7. 数据模型（A 档已建 9 张表；B 档表仍为设计预留）

> 所有表：`id BIGINT UNSIGNED AUTO_INCREMENT` 主键；对前端与 IM 下发时由应用层转为字符串。
> 时间列：`DATETIME(3)`，应用层统一写入 UTC。
> 外键：不使用数据库外键，全部为逻辑外键，由应用层保证引用一致性。
> **M1 只落地 `account_users`、`account_credentials`、`account_sessions`**；其余表是后续域的设计预留，转正时再新增迁移。

### 7.1 `account_users`（✅ 已实现）

```sql
CREATE TABLE account_users (
  id            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY COMMENT '业务 userID；对 IM 下发时转为字符串',
  login_name    VARCHAR(64)  NOT NULL COMMENT '登录名：去空格并转小写后存储，3-64 位，仅字母/数字/下划线',
  nickname      VARCHAR(64)  NOT NULL DEFAULT '' COMMENT '昵称；注册时为空则回退为 login_name，最多 64 个字符',
  avatar_key    VARCHAR(255) NOT NULL DEFAULT '' COMMENT '头像对象存储 key，不存完整 URL',
  bio           VARCHAR(255) NOT NULL DEFAULT '' COMMENT '个人简介',
  status        TINYINT      NOT NULL DEFAULT 1 COMMENT '1正常 2冻结 3注销中 4已注销',
  im_status     TINYINT      NOT NULL DEFAULT 0 COMMENT 'IM 开通状态：0待开通 1已开通 2失败',
  im_synced_at  DATETIME(3)  NULL COMMENT '最近一次与 IM 同步成功的时间',
  last_login_at DATETIME(3)  NULL COMMENT '最近一次登录成功时间',
  created_at    DATETIME(3)  NOT NULL,
  updated_at    DATETIME(3)  NOT NULL,
  UNIQUE KEY uk_login_name (login_name),
  KEY idx_status (status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
```

> `id` 即业务 userID，注册 IM 时原样转字符串传给 goim `/user/user_register`，不设 `im_user_id`、不做映射。`avatar_key/bio` 已由 `/profile` 接口读写；`im_status/im_synced_at` 由 IM 开通流程写入。

### 7.2 `account_credentials`（✅ 已实现）

```sql
CREATE TABLE account_credentials (
  user_id       BIGINT UNSIGNED NOT NULL PRIMARY KEY COMMENT '逻辑关联 account_users.id',
  password_hash VARCHAR(255) NOT NULL COMMENT 'argon2id 编码串',
  updated_at    DATETIME(3)  NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
```

### 7.3 `account_sessions`（✅ 已实现）

```sql
CREATE TABLE account_sessions (
  id           BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY COMMENT 'sid；写入 JWT 的 sid 声明后以字符串输出',
  user_id      BIGINT UNSIGNED NOT NULL,
  family_id    VARCHAR(40)  NOT NULL COMMENT '刷新轮换家族 ID（acc_ + UUIDv7）；同一登录链路共享，重放时整族撤销',
  refresh_hash CHAR(64)     NOT NULL COMMENT 'refresh token 的 SHA-256 十六进制摘要；只存摘要',
  rotated_from BIGINT UNSIGNED NULL COMMENT '由哪个会话轮换而来；NULL 为首登',
  platform     TINYINT      NOT NULL COMMENT '1 iOS 2 Android 3 Windows 4 Mac 5 Web 11 HarmonyOS',
  device_id    VARCHAR(64)  NOT NULL,
  user_agent   VARCHAR(255) NOT NULL DEFAULT '',
  ip           VARCHAR(45)  NOT NULL DEFAULT '',
  expires_at   DATETIME(3)  NOT NULL,
  revoked_at   DATETIME(3)  NULL,
  rotated_at   DATETIME(3)  NULL,
  last_seen_at DATETIME(3)  NULL,
  created_at   DATETIME(3)  NOT NULL,
  UNIQUE KEY uk_refresh_hash (refresh_hash),
  KEY idx_user_platform (user_id, platform),
  KEY idx_family (family_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
```

生命周期与轮换家族语义：

- 创建：`revoked_at`/`rotated_at` 均为 NULL，`family_id` 为 `acc_<uuidv7>`（40 字符），便于区分来源。
- 轮换：旧行 `rotated_at` 写入时间，新行 `family_id` 继承旧行、`rotated_from=旧 sid`；同一家族的所有会话共享“一次登录链”。
- 撤销：登出/踢出/改密写 `revoked_at`；重放检测按 `family_id` 整族撤销。
- 活跃判定：`revoked_at IS NULL AND rotated_at IS NULL AND expires_at > now`；Redis 活跃标记 TTL 与 `expires_at` 对齐。
- 索引：`uk_refresh_hash` 支撑精确定位；`idx_user_platform` 支撑每平台会话上限；`idx_family` 支撑整族撤销。

### 7.4 `account_devices`（✅ 已建表，migration `000003`）

```sql
CREATE TABLE account_devices (
  id             BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  user_id        BIGINT UNSIGNED NOT NULL,
  device_id      VARCHAR(64)  NOT NULL,
  platform       TINYINT      NOT NULL,          -- 1 iOS 2 Android 3 Windows 4 Mac 5 Web 11 HarmonyOS
  app_version    VARCHAR(32)  NOT NULL DEFAULT '',
  push_token     VARCHAR(255) NOT NULL DEFAULT '', -- 推送 token，空表示未开启（当前仅预留）
  last_active_at DATETIME(3)  NOT NULL,
  created_at     DATETIME(3)  NOT NULL,
  updated_at     DATETIME(3)  NOT NULL,
  UNIQUE KEY uk_user_device (user_id, device_id),
  KEY idx_user_active (user_id, last_active_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
```

注册与登录成功会在同一事务内 upsert 当前设备；`DELETE /devices/{deviceId}` 同时撤销该设备全部会话，提交后清理 Redis 活跃标记，并调用 goim `force_logout{platformID, deviceIDs}` 断开该设备 WS、按平台失效 IM token，同时清除业务侧 `im:token` 缓存。goim 的取消失效粒度是设备（同一设备的多条会话共享 deviceID，无法只踢其中一条），因此撤销任一会话都要踢该设备：被撤销的会话即使 access token 未过期，也因鉴权中间件的活跃校验而无法重连；同设备仍有效的会话会重新握手并换取新 token 自动恢复。IM 踢出失败只记日志，不回滚设备移除。首版不采集机型/OS 版本，也没有独立设备状态位（以会话与最近活跃时间判断）。

### 7.5 `client_configs`（✅ 已建表，migration `000004`）

```sql
CREATE TABLE client_configs (
  id         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  platform   TINYINT      NOT NULL DEFAULT 0,   -- 0 全平台默认，具体平台行覆盖
  version    INT          NOT NULL DEFAULT 1,   -- 递增后 ETag 失效
  content    JSON         NOT NULL,             -- features/limits/minAppVersion
  created_at DATETIME(3)  NOT NULL,
  updated_at DATETIME(3)  NOT NULL,
  UNIQUE KEY uk_platform (platform)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
```

`platform=0` 为默认行，具体平台行覆盖默认值；读取时回退顺序为“平台行 → 默认行 → 代码内置默认值”。

### 7.6 `file_objects`（✅ 已建表，migration `000005` + `000006`）

```sql
CREATE TABLE file_objects (
  id              BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  owner_user_id   BIGINT UNSIGNED NOT NULL,
  purpose         VARCHAR(32)  NOT NULL,      -- avatar/chat_image/chat_file/attachment
  conversation_id VARCHAR(64)  NOT NULL DEFAULT '', -- 聊天资源绑定的会话；avatar/attachment 为空
  bucket          VARCHAR(64)  NOT NULL,
  object_key      VARCHAR(255) NOT NULL,
  mime            VARCHAR(128) NOT NULL,
  size_bytes      BIGINT       NOT NULL DEFAULT 0,
  sha256          CHAR(64)     NOT NULL DEFAULT '',
  status          TINYINT      NOT NULL DEFAULT 0, -- 0待上传 1就绪 2已删除
  created_at      DATETIME(3)  NOT NULL,
  UNIQUE KEY uk_object_key (bucket, object_key),
  KEY idx_owner (owner_user_id, purpose),
  KEY idx_status_created (status, created_at),
  KEY idx_conversation (conversation_id, status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
```

### 7.7 `friend_relations`（✅ 已建表，migration `000007`）

好友业务扩展表：事实源在 goim，本表**不是关系镜像**，只存 business 独有的备注与来源留痕。

```sql
CREATE TABLE friend_relations (
  id             BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  owner_user_id  BIGINT UNSIGNED NOT NULL,             -- 归属用户，逻辑关联 account_users.id
  friend_user_id BIGINT UNSIGNED NOT NULL,             -- 好友用户，逻辑关联 account_users.id
  remark         VARCHAR(64) NOT NULL DEFAULT '',      -- 业务备注：接口暂未开放设置
  source         INT         NOT NULL DEFAULT 0,       -- 建立来源留痕，读取不依赖
  created_at     DATETIME(3) NOT NULL,                 -- 扩展行创建时间（业务视角的关系建立时间）
  updated_at     DATETIME(3) NOT NULL,
  deleted_at     DATETIME(3) NULL,                     -- 软删；重新成为好友时复用同一行复活
  UNIQUE KEY uk_owner_friend (owner_user_id, friend_user_id),
  KEY idx_friend_user (friend_user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
```

- 列表读取以 IM 为准：只按当前页好友 ID 批量查本表，命中则覆盖 `remark`，未命中用 IM 备注；分页与 `total` 均来自 IM。
- 写入：同意好友（双向）、拉黑（本人一侧）各留痕一行；删除好友、解除拉黑软删对应行；全部尽力而为，失败只记日志。
- 不存在漂移：没有全量镜像，就没有回填与对账；绕过 business 直接改 IM 也不需要同步本地。
- 本表不存昵称与头像，也不按 `account_users` 联结；需要业务属性筛选/统计时再在查询侧关联。

### 7.8 `friend_blacks`（✅ 已建表，migration `000008`）

黑名单业务扩展表：与好友表相互独立（拉黑不解除好友），语义与 §7.7 一致。

```sql
CREATE TABLE friend_blacks (
  id            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  owner_user_id BIGINT UNSIGNED NOT NULL,          -- 拉黑发起用户
  black_user_id BIGINT UNSIGNED NOT NULL,          -- 被拉黑用户
  source        INT         NOT NULL DEFAULT 0,    -- 来源留痕
  created_at    DATETIME(3) NOT NULL,              -- 扩展行创建时间（业务受理时间）
  updated_at    DATETIME(3) NOT NULL,
  deleted_at    DATETIME(3) NULL,
  UNIQUE KEY uk_owner_black (owner_user_id, black_user_id),
  KEY idx_black_user (black_user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
```

- 黑名单列表完全走 IM，本表不参与组装；仅用于审计、风控（谁在何时拉黑了谁）与后续原因/备注类字段。

### 7.9 `group_extensions`（✅ 已建表，migration `000009`）

群组业务扩展表：事实源在 goim（群资料、成员、角色），本表**不是群组镜像**，只存 business 独有的
业务分类、组织架构映射与入群审批设置。

```sql
CREATE TABLE group_extensions (
  group_id          VARCHAR(64)     NOT NULL COMMENT 'goim 群 ID（g_<id>/sg_<id>），逻辑主键',
  owner_user_id     BIGINT UNSIGNED NOT NULL COMMENT '群主业务用户 ID，便于业务侧反查',
  business_category TINYINT         NOT NULL DEFAULT 0 COMMENT '业务分类：0 未标记 / 1 内部团队 / 2 外部项目 / 3 客服群 / 4 通知群',
  dept_id           BIGINT UNSIGNED NULL COMMENT '组织架构映射：关联部门 ID（可为空）',
  business_note     VARCHAR(256)    NOT NULL DEFAULT '' COMMENT '业务用途说明',
  join_approval     TINYINT(1)      NOT NULL DEFAULT 0 COMMENT '入群是否需要业务侧额外审批（与 IM NeedVerification 解耦）',
  created_at        DATETIME(3)     NOT NULL,
  updated_at        DATETIME(3)     NOT NULL,
  deleted_at        DATETIME(3)     NULL COMMENT '软删；群解散或业务侧清理时标记',
  UNIQUE KEY uk_group (group_id),
  KEY idx_owner (owner_user_id),
  KEY idx_dept (dept_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='群组业务扩展表';
```

- 读取：群列表按当前页 `group_id` 批量查本表，详情按单个 `group_id` 查；命中则覆盖业务字段，
  未命中或读取失败返回零值（`deptId` 为 `null`），不影响 IM 数据的可用性。
- 写入：建群 upsert、改资料按需 upsert、转让群主同步 `owner_user_id`、解散群软删；全部尽力而为，失败只记日志。
- 不存在漂移：没有全量镜像，就没有回填与对账；绕过 business 直接改 IM 群组也不需要同步本地。
- 本表不存群名、群头像与成员，也不与 `account_users` 建外键；成员昵称/头像在读取时批量关联账号资料。

### 7.10 `app_configs`（⏳ 规划中，未建表）

```sql
CREATE TABLE app_configs (
  id         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  config_key VARCHAR(64)  NOT NULL,
  value      JSON         NOT NULL,
  version    INT          NOT NULL DEFAULT 1,
  status     TINYINT      NOT NULL DEFAULT 1,  -- 1生效 0下线
  updated_by BIGINT UNSIGNED NOT NULL DEFAULT 0,
  updated_at DATETIME(3)  NOT NULL,
  UNIQUE KEY uk_key (config_key)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
```

### 7.11 `notifications`（⏳ 规划中，未建表）

```sql
CREATE TABLE notifications (
  id         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  user_id    BIGINT UNSIGNED NOT NULL,
  type       VARCHAR(32)  NOT NULL,
  title      VARCHAR(128) NOT NULL,
  body       VARCHAR(1024) NOT NULL,
  payload    JSON         NULL,
  read_at    DATETIME(3)  NULL,
  created_at DATETIME(3)  NOT NULL,
  KEY idx_user_created (user_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
```

### 7.12 `audit_logs`（⏳ 规划中，未建表）

```sql
CREATE TABLE audit_logs (
  id          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  actor_id    BIGINT UNSIGNED NOT NULL,
  action      VARCHAR(64)  NOT NULL,
  resource    VARCHAR(64)  NOT NULL,
  resource_id VARCHAR(64)  NOT NULL DEFAULT '',
  detail      JSON         NULL,
  ip          VARCHAR(45)  NOT NULL DEFAULT '',
  request_id  VARCHAR(64)  NOT NULL DEFAULT '',
  created_at  DATETIME(3)  NOT NULL,
  KEY idx_actor_created (actor_id, created_at),
  KEY idx_resource (resource, resource_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
```

IM 开通补偿使用通用 `outbox_events` 表（见 §4.14，✅）。管理员角色未来用 `admin_users(user_id, role, status)` 单表，权限点后续再拆（⏳）。

---

## 8. 关键接口分组

业务接口统一前缀 `/biz-api/v1`（goim 的 `/api/v1` 保留给 IM SDK）；业务响应体 `{code,msg,data}`，`X-Request-ID` 回写。

鉴权标记：🔓 公开、🔐 用户 access token、🛡 管理员 token、🖥 内部/探针。

实现标记：**✅ 已注册路由**、**⏳ 规划中（未注册路由）**、**❌ 不做（委托 goim 或不实现）**。

前端接入的设备标识、请求头与示例见 [FRONTEND_INTEGRATION.md](./FRONTEND_INTEGRATION.md)。

### 8.1 账号 `/account`（✅ 已实现）

| 方法 | 路径 | 鉴权 | 说明 | 状态 |
|---|---|---|---|---|
| POST | `/account/register` | 🔓 | 注册（登录名+密码；设备标识走 `X-Device-Id` 头），成功后直接返回令牌与会话信息 | ✅ |
| POST | `/account/login` | 🔓 | 登录，按 `X-Client-Platform` 建会话，`X-Device-Id` 必填 | ✅ |
| POST | `/account/refresh` | 🔓(refresh) | 轮换 refresh，返回新 access + 新 refresh | ✅ |
| POST | `/account/logout` | 🔐 | 撤销当前会话 | ✅ |
| GET | `/account/sessions` | 🔐 | 当前用户活跃会话列表 | ✅ |
| POST | `/account/sessions/revoke` | 🔐 | 按 body `sessionId` 踢指定会话 | ✅ |
| PUT | `/account/password` | 🔐 | 改密，撤销其他会话 | ✅ |
| DELETE | `/account` | 🔐 | 注销（冷却期 + 异步清理） | ✅ 已注册 |

`POST /account/login` 实际请求/响应（`types.LoginRequest` / `types.AuthResp`）：

```json
// request（Header: X-Device-Id 必填；X-Client-Platform 可省略，默认 web；X-Client-Version 可选）
{ "loginName": "alice", "password": "••••••" }
// response（HTTP 200）
{
  "code": 0,
  "msg": "success",
  "data": {
    "user": { "userId": "123", "loginName": "alice", "nickname": "Alice" },
    "token": { "accessToken": "eyJ...", "expiresIn": 900 },
    "refreshToken": "opaque-32-bytes...",
    "refreshExpiresIn": 2592000,
    "sessionId": "456",
    "platform": 5
  }
}
```

注册请求额外支持可选 `nickname`；refresh 请求为 `{ "refreshToken": "..." }`；踢会话请求为 `{ "sessionId": "456" }`；改密请求为 `{ "oldPassword": "...", "newPassword": "..." }`。账号响应**不包含 IM 信息**，IM 凭证统一走 `/im/token`（✅）。

### 8.2 IM 凭证 `/im`（✅ 已实现）

| 方法 | 路径 | 鉴权 | 说明 | 状态 |
|---|---|---|---|---|
| POST | `/im/token` | 🔐 + IP 限流 | 获取当前业务会话的 IM token（按会话 sid 缓存） | ✅ |
| GET | `/im/status` | 🔐 | IM 账号开通状态（0 待开通 / 1 已开通 / 2 失败） | ✅ |
| POST | `/im/retry` | 🔐 + IP 限流 | 手动重试 IM 开通，返回与 status 相同的结构 | ✅ |

请求：`POST /im/token` 无请求体；平台取自 access token 的 claims，客户端不能改写。
响应：`IMTokenResp` 为 `{ userId, token, expireTimeSeconds, apiBaseUrl, wsUrl, platformId }`，`IMStatusResp` 为 `{ userId, status, syncedAt }`；详见 §4.5。`userId` 同时就是 IM userID。

### 8.3 资料 `/profile`（✅ 最小闭环）

| 方法 | 路径 | 鉴权 | 说明 | 状态 |
|---|---|---|---|---|
| GET | `/profile/me` | 🔐 | 当前用户资料（返回 `nickname/avatarKey/avatarUrl/bio`） | ✅ |
| PUT | `/profile/me` | 🔐 | 更新昵称/头像 key/bio，同事务写入 `profile_sync` outbox 并同步 goim | ✅ |
| POST | `/profile/batch` | 🔐 | 批量取公开资料（昵称/头像 key/avatarUrl，最多 100 个） | ✅ |
| GET | `/profile/users/{userId}` | 🔐 | 单个公开资料，不存在返回 1004 | ✅ |
| PUT | `/profile/me/extended` | 🔐 | 扩展字段（地区/性别/签名/自定义 JSON） | ⏳ |

### 8.4 设备 `/devices`（✅ 已实现）

| 方法 | 路径 | 鉴权 | 说明 | 状态 |
|---|---|---|---|---|
| GET | `/devices` | 🔐 | 我的设备列表（按最近活跃时间倒序，不含推送 token） | ✅ |
| DELETE | `/devices/{deviceId}` | 🔐 | 移除设备并撤销该设备的全部活跃会话 | ✅ |

设备登记落在 `account_devices`，以 `(user_id, device_id)` 为唯一键；注册与登录成功都会在同一事务内自动 upsert 当前设备（`X-Device-Id` 必填，`X-Client-Version` 可选），因此不提供独立注册接口。重复登录覆盖平台/版本，保留首次注册时间。移除设备与撤销会话在同一事务内完成，提交后清理 Redis 活跃标记，并按会话所属 `(platform, deviceID)` 调用 goim 踢下线、清除 IM token 缓存；踢出失败不阻塞业务撤销。

### 8.5 客户端配置 `/client-config`（✅ 已实现）

| 方法 | 路径 | 鉴权 | 说明 | 状态 |
|---|---|---|---|---|
| GET | `/client-config?platform=5&appVersion=1.0.0` | 🔓 | 返回配置 + `ETag`/`configVersion`；304 支持 | ✅ |
| GET | `/client-config/schema` | 🔓 | 配置项元数据（类型/默认值/适用范围） | ✅ |

配置存放在 `client_configs`：`platform=0` 为全平台默认，具体平台行覆盖默认值；`version` 递增后 ETag 失效。读取时优先匹配平台行，缺失回退 `platform=0`，表中完全没有记录时回退代码内置默认值。ETag 格式为 `"cfg-<platform>-<version>"`，`If-None-Match` 命中返回 304 且无 body。当前未提供管理端写接口，配置调整通过运营 SQL（递增 `version`）完成。

响应示例：

```json
{
  "configVersion": 12,
  "features": { "voiceMessage": false, "fileUpload": true },
  "im": { "apiBaseUrl": "...", "wsUrl": "...", "platformId": 5 },
  "limits": { "maxUploadBytes": 104857600, "maxAvatarBytes": 5242880 },
  "minAppVersion": { "web": "1.0.0", "desktop": "1.0.0" }
}
```

### 8.6 文件 `/files`（✅ 已注册，过期 pending 与删除态对象回收 ✅）

`file_objects` 表（migration `000005`，`000006` 增加 `conversation_id`）、S3 适配层（`internal/pkg/storage/s3`）与文件服务（`internal/service/file`）已就绪。

| 方法 | 路径 | 鉴权 | 说明 | 状态 |
|---|---|---|---|---|
| POST | `/files/presign` | 🔐 | 申请单文件上传：校验 purpose/mime/size，返回 fileId + PUT URL；purpose 支持 avatar、chat_image、chat_file、attachment；chat 用途必须传 conversationId | ✅ |
| POST | `/files/{fileId}/complete` | 🔐 | 客户端上传完成后校验对象并置为 ready | ✅ |
| POST | `/files/multipart/presign` | 🔐 | 申请分片上传（attachment / chat_file 8MB–200MB），返回全部分片 URL | ✅ |
| POST | `/files/{fileId}/multipart/complete` | 🔐 | 合并分片并二次校验，置为 ready | ✅ |
| POST | `/files/{fileId}/multipart/parts` | 🔐 | 刷新分片签名（复用 uploadId，可指定分片） | ✅ |
| POST | `/files/{fileId}/multipart/abort` | 🔐 | 取消未完成的分片上传 | ✅ |
| GET | `/files/{fileId}/url` | 🔐 | 现签 GET URL；avatar 允许非 owner，chat 资源仅会话成员，attachment 仅本人 | ✅ |
| DELETE | `/files/{fileId}` | 🔐 | 软删（仅本人/管理端） | ✅ |
| POST | `/files/chat-attachment/presign` | 🔐 | 通用聊天附件签名 | ❌ 不做（由通用 `/files/presign` + `purpose=chat_file` 覆盖） |

`POST /files/presign` 目标请求/响应：

```json
// request
{ "purpose": "chat_image", "conversationId": "si_123_456", "fileName": "pic.jpg", "mime": "image/jpeg", "size": 120000, "sha256": "..." }
// response
{ "fileId": "18", "objectKey": "chat_image/123/uuid.jpg", "uploadUrl": "https://...X-Amz-Signature=...",
  "method": "PUT", "headers": { "Content-Type": "image/jpeg" }, "expiresAt": 1763000600 }
```

实现约定（✅）：

- 对象键由服务端统一生成：仅公开头像为 `public/avatar/{userId}/file_<uuid>.{ext}`，其余用途为 `{purpose}/{userId}/file_<uuid>.{ext}`；客户端不能指定；文件名不参与路径，`file_` 前缀用于区分来源。
- 单文件用途：`avatar` JPEG/PNG/WebP，≤ 5MB；`chat_image` JPEG/PNG/WebP/GIF，≤ 8MB，不支持分片；`chat_file`、`attachment` 单文件 ≤ 8MB；预签名 PUT URL 默认 15 分钟。
- 分片上传仅 `attachment` 与 `chat_file`：8MB < size ≤ 200MB，固定 8MB 分片、最多 100 片；分片预签名默认 2 小时（`storage.multipart_presign_expire`），单文件 PUT 与 GET URL 仍为 15 分钟（`storage.presign_expire`）。`chat_file`/`attachment` MIME 白名单：JPEG/PNG/WebP/GIF、MP3/WAV/AMR/M4A/AAC、PDF、ZIP、TXT、MP4、DOCX/XLSX/PPTX。
- `attachment` 单文件上限 8MB；超过时返回 1001，提示改用分片接口。
- 分片 `upload_id` 随 pending 记录落库，complete/abort 由服务端按 `fileId` 定位，客户端无需回传。
- 续期接口 `POST /files/{fileId}/multipart/parts` 复用原 uploadId 与 objectKey，不产生新记录；`partNumbers` 为空刷新全部分片，否则必须严格递增且 ≤ partCount；已 ready 返回 1005。
- `complete`（含分片）通过 `HeadObject` 校验对象存在、实际大小与 Content-Type，通过后置 ready，重复调用幂等。
- 会话绑定：`chat_image`/`chat_file` 必须传 `conversationId`（单聊 `si_<id1>_<id2>`，群聊 `g_<groupID>`/`sg_<groupID>`）。会话 ID 由 goim 权威生成，biz 只校验格式并原样保存、不重排。单聊校验 owner 是两端之一；群聊上传时通过 goim `get_group_member_user_id`（以当前会话用户身份调用）校验 owner 在群，IM 不可用或会话缺失时返回 9002（fail closed）。非 chat 用途传了 `conversationId` 返回 1001。
- 访问 URL：仅 avatar 在 `FileView.url` 返回稳定公开地址；chat 资源与 attachment 的 `url` 为空，需调用 `/files/{fileId}/url` 现签（默认 15 分钟）。owner 与 avatar 直接放行；单聊校验请求者是两端之一；群聊实时校验请求者在群（Redis 缓存 60s，失败不缓存并返回 9002）；无权限统一返回 1004。历史 `conversation_id=''` 的 chat 记录仅 owner 可访问。
- 删除为软删并尽力删除对象；pending 分片上传执行 Abort；对象删除失败只记日志，由清理任务（⏳，按 `expires_at` / `status=deleted` / 残留 upload_id）回收。
- 对象存储未配置时接口返回 9002，不影响服务启动。

### 8.7 好友 `/friends`（✅ 已实现，BFF 转发 goim 关系链 + 业务扩展表）

关系链事实源在 goim（MongoDB），业务侧不做反向权威写入：申请收发与处理、删除好友、拉黑等写操作先调 IM，
成功后只在扩展表留痕（`friend_relations` / `friend_blacks`），扩展写失败只记日志、不回滚 IM 结果。
`internal/client/goim/relation.go` 封装 im-api 接口，`internal/adapter/im/relation.go` 把 im-api 业务码映射为
`ports.IMFriendClient` 的端口错误（`IMFriendClient` 是 `ports.IMClient` 的子接口，好友域只依赖这个更窄的端口），
`internal/service/friend` 做编排、扩展字段补全与错误码映射，
`internal/repository/friend` 负责扩展表持久化。

| 方法 | 路径 | 鉴权 | 说明 | 状态 |
|---|---|---|---|---|
| GET | `/friends` | 🔐 | 好友列表（page/pageSize，返回 total + items） | ✅ |
| GET | `/friends/search` | 🔐 | 用户搜索：纯数字按 userID 精确、其余按昵称模糊；过滤自己 | ✅ |
| GET | `/friends/applies` | 🔐 | 收到的好友申请（handleResult 0/1/-1） | ✅ |
| GET | `/friends/applies/self` | 🔐 | 发出的好友申请 | ✅ |
| POST | `/friends/applies` | 🔐 | 按 userID 发起好友申请（可带 message） | ✅ |
| POST | `/friends/applies/response` | 🔐 | 处理申请：`agree=true` 同意、false 拒绝 | ✅ |
| DELETE | `/friends/{userId}` | 🔐 | 删除好友关系（仅删除本人一侧） | ✅ |
| GET | `/friends/blacks` | 🔐 | 黑名单列表 | ✅ |
| POST | `/friends/blacks` | 🔐 | 拉黑用户（不自动解除好友） | ✅ |
| DELETE | `/friends/blacks/{userId}` | 🔐 | 解除拉黑（记录不存在按幂等成功） | ✅ |

实现约定（✅）：

- 分页 `page` 缺省 1，`pageSize` 缺省 20、上限 100；超过上限返回 1001。
- 目标 userID 必须是正整数且不能是自己；非法返回 1001，未在 IM 注册返回 1004。
- 已是好友、申请已处理返回 1005；被对方拉黑返回 1003；好友关系不存在返回 1004。
- 昵称搜索经 goim 直接作为正则执行，业务层拒绝 `\ ^ $ | ? * + ( ) [ ] { }` 等元字符，避免正则注入与遍历。
- 搜索结果会过滤当前用户；`total` 仍是 IM 返回的匹配总数，不做扣减。
- IM 未配置或调用失败统一返回 9002，好友功能不可用但不影响其它域。
- 好友备注（`set_friend_remark`）暂不开放：`remark` 目前回显 IM 的备注；业务备注字段已在扩展表预留。

扩展表语义（✅）：

- 列表与分页**完全以 IM 为准**：好友/黑名单/申请的 `total`、排序、分页都由 goim 决定，本地不做镜像。
- 好友列表额外按当前页好友 ID 批量查 `friend_relations`：命中且有非空 `remark` 则覆盖 IM 备注，
  未命中或读取失败时回退 IM 数据（扩展字段是可选增强，不因数据库异常影响列表可用性）。
- 写入仅为留痕：同意申请双向 upsert、拉黑本人一侧 upsert、删除好友/解除拉黑软删；全部尽力而为，
  失败只记日志、不回滚 IM 结果。
- 没有回填与对账：绕过 business 直接调用 goim 改动关系，本地无需同步也不会产生不一致；
  本表只影响备注等业务字段。
- 昵称与头像直接取 IM 返回（业务资料变更经既有 outbox 同步到 IM），不再关联 `account_users`。

### 8.8 群组 `/groups`（✅ 已实现，BFF 转发 goim 群组 + 业务扩展表）

群与成员事实源在 goim，业务侧不做反向权威写入：建群、改资料、邀请/踢人、转让群主、角色调整、解散等
写操作先调 IM，成功后只在 `group_extensions` 留痕，扩展写失败只记日志、不回滚 IM 结果。
`internal/client/goim/group.go` 封装 im-api 群组接口，`internal/adapter/im/group.go` 把 im-api 业务码映射为
`ports.IMGroupClient` 的端口错误（`IMGroupClient` 是 `ports.IMClient` 的子接口，群组域只依赖这个更窄的端口），
`internal/service/group` 做编排、扩展字段补全与错误码映射，`internal/repository/group` 负责扩展表持久化。

| 方法 | 路径 | 鉴权 | 说明 | 状态 |
|---|---|---|---|---|
| POST | `/groups` | 🔐 | 建群（初始成员/管理员 + 业务扩展字段） | ✅ |
| GET | `/groups` | 🔐 | 我加入的群（page/pageSize，返回 total + items） | ✅ |
| GET | `/groups/{id}` | 🔐 | 群详情 | ✅ |
| PATCH | `/groups/{id}` | 🔐 | 更新群资料与业务扩展字段（全部可选） | ✅ |
| DELETE | `/groups/{id}` | 🔐 | 解散群（仅群主） | ✅ |
| POST | `/groups/{id}/join` | 🔐 | 申请/加入群（请求体可为空） | ✅ |
| POST | `/groups/{id}/leave` | 🔐 | 退出群 | ✅ |
| GET | `/groups/{id}/members` | 🔐 | 群成员列表（keyword 在业务侧过滤） | ✅ |
| POST | `/groups/{id}/members` | 🔐 | 批量邀请入群 | ✅ |
| DELETE | `/groups/{id}/members/{userId}` | 🔐 | 移除群成员 | ✅ |
| POST | `/groups/{id}/members/{userId}/mute` | 🔐 | 禁言群成员（mutedSeconds 秒） | ✅ |
| DELETE | `/groups/{id}/members/{userId}/mute` | 🔐 | 取消群成员禁言 | ✅ |
| POST | `/groups/{id}/mute` | 🔐 | 全员禁言（仅群主） | ✅ |
| DELETE | `/groups/{id}/mute` | 🔐 | 解除全员禁言（仅群主） | ✅ |
| GET | `/groups/{id}/applications` | 🔐 | 入群申请列表（群主/管理员，page/pageSize） | ✅ |
| POST | `/groups/{id}/applications/{userId}` | 🔐 | 处理入群申请（approve 同意/拒绝） | ✅ |
| POST | `/groups/{id}/transfer` | 🔐 | 转让群主 | ✅ |
| POST | `/groups/{id}/admins` | 🔐 | 设置管理员（roleLevel=1） | ✅ |
| DELETE | `/groups/{id}/admins` | 🔐 | 解除管理员（roleLevel=0） | ✅ |

实现约定（✅）：

- `groupID` 是 goim 生成的字符串主键（`g_<id>` / `sg_<id>`），业务侧不做数字解析与二次生成。
- 分页 `page` 缺省 1，`pageSize` 缺省 20、上限 100；超过上限返回 1001。
- 单次 `userIDs` / `memberUserIDs` / `invitedUserIDs` 上限 50，userId 必须是纯数字。
- 群不存在或已解散返回 1004，无权限或不是群成员返回 1003，IM 未配置或调用失败返回 9002，
  登录会话缺失/失效返回 9002（提示重新登录）。
- **全部群组接口都以当前会话用户身份调用**（含列表、详情、成员等读接口）：goim 的群组接口按「token 所属用户
  在本群的角色」鉴权（`requireGroupAdmin/Owner` 不豁免 IM 超级管理员），用 admin token 会因操作者不在群内而返回 1002。
  会话 token 由 `adapter/im.SessionTokenSource` 按 sid 兑换并缓存（平台取自会话），
  `internal/middlewares/auth.go` 把登录会话写入 `Request.Context()`（`pkg/reqctx`），适配器通过 `asCaller` 注入；
  无会话时返回 `ports.ErrNoSession`，**不得回退 admin token**。好友域与文件域群成员校验同理。
- 改群资料走 `/group/set_group_info_ex`：`set_group_info` 的请求体包在 `groupInfoForSet` 里且未传字段会被写成空值。
- `set_group_info_ex` 与 `set_group_member_info` 的可选字段在 goim 侧是 `wrapperspb.StringValue/Int32Value`，
  JSON 必须发 `{"value": ...}` 而不是裸值，否则返回 90001（`cannot unmarshal ... into Go struct field`）；
  biz 侧用自定义 `MarshalJSON` 统一封装，调用方仍按 `*string/*int32` 传参。
- 入群接口的 `inviterUserID` 在 goim 侧表示「入群用户本人」，不是邀请人，必须传操作者自身。
- 管理员设置复用 `set_group_member_info` 的 `roleLevel` 字段，不单独建表。
  该接口请求体是 `{members:[{groupID,userID,roleLevel:{value:N}}]}`；业务侧角色值为 1 管理员、2 群主、其余普通成员，
  适配器负责与 goim 常量（60/100/20）双向转换，读取成员列表时也会归一化为 1/2/0。

扩展表语义（✅）：

- 群列表/详情**完全以 IM 为准**：`total`、排序、分页都由 goim 决定，本地不做镜像。
- 业务字段（`businessCategory/deptId/businessNote/joinApproval`）按 `group_id` 批量补全，读取失败降级为零值。
- 写入仅为留痕：建群 upsert、转让群主更新 `owner_user_id`、解散软删；全部尽力而为。
- 成员昵称与头像优先取业务侧账号资料（`ports.UserProfileReader`，由账号仓储适配），账号资料缺失时回退 IM 群名片；
  因此与 IM 客户端的群昵称可能不同。
- 成员搜索在业务侧完成：goim 的 `keyword` 匹配的是群名片且不分页切片，故业务侧拉全量成员后
  按业务昵称（纯数字同时匹配 userId）过滤并分页，`total` 为过滤后的数量。

### 8.9 通知 `/notifications`（⏳ 规划中，未注册路由）

| 方法 | 路径 | 鉴权 | 说明 | 状态 |
|---|---|---|---|---|
| GET | `/notifications` | 🔐 | 分页列表（站内信） | ⏳ |
| POST | `/notifications/read` | 🔐 | 批量已读 | ⏳ |
| GET | `/notifications/unread-count` | 🔐 | 未读数 | ⏳ |

首版行为：**不注册路由**；契约仅保留在文档中。当前未建 `notifications` 表。

### 8.10 管理端 `/admin`（⏳ 规划中，未注册路由）

| 方法 | 路径 | 鉴权 | 说明 | 状态 |
|---|---|---|---|---|
| POST | `/admin/auth/login` | 🔓 | 管理员登录（独立会话、严格限流） | ⏳ |
| GET | `/admin/users` | 🛡 | 分页/搜索 | ⏳ |
| GET | `/admin/users/{id}` | 🛡 | 详情（会话、设备、文件） | ⏳ |
| PATCH | `/admin/users/{id}/status` | 🛡 | 冻结/解冻 | ⏳ |
| GET | `/admin/sessions` | 🛡 | 在线/历史会话 | ⏳ |
| POST | `/admin/sessions/{sid}/revoke` | 🛡 | 强制下线 | ⏳ |
| GET | `/admin/files` | 🛡 | 文件列表/审计 | ⏳ |
| DELETE | `/admin/files/{id}` | 🛡 | 删除对象与元数据 | ⏳ |
| GET | `/admin/configs` | 🛡 | 配置列表 | ⏳ |
| PUT | `/admin/configs/{key}` | 🛡 | 写入并递增版本 | ⏳ |
| POST | `/admin/announcements` | 🛡 | 发公告（写 notifications + 调 goim 业务通知） | ⏳ |
| GET | `/admin/audit-logs` | 🛡 | 审计检索 | ⏳ |
| GET | `/admin/stats/overview` | 🛡 | 用户/会话/文件/登录趋势 | ⏳ |

首版行为：**不注册任何管理端路由**（含登录）。运营如需紧急操作，先用 goim 现有接口与数据库脚本。

### 8.11 会话 / 消息 / 关系 / 推送（❌ 委托 goim / ⏳ 业务扩展仅文档）

**C 档：委托 goim，业务后端不注册路由（❌ 不做）**

| 域 | 权威路径 | 说明 | 状态 |
|---|---|---|---|
| 会话列表/详情/增量 | `/api/v1/conversation/*` | SDK 直接调用，服务端已实现 | ❌ 不做 |
| 消息历史/拉取/已读 | `/api/v1/msg/pull_msg_by_seq`、`/msg/mark_*` | 客户端走 SDK，服务端按 seq 拉取 | ❌ 不做 |
| 消息搜索 | `/api/v1/msg/search_msg` | 管理端/客服检索 | ❌ 不做 |
| 好友/黑名单 | `/api/v1/relation/*` | 服务端已实现；业务侧 `/friends` 为 BFF 转发 + 业务扩展表（见 §8.7） | 🟡 BFF 已提供 |
| 群组/群成员 | `/api/v1/group/*` | 服务端已实现 | ❌ 不做 |

**B 档：业务扩展契约（⏳ 规划中，未注册路由）**

| 方法 | 路径 | 职责 | 扩展点 |
|---|---|---|---|
| GET | `/conversation-ext/{conversationId}` | 业务扩展属性（标签/备注/分组） | 转正时读 `conversation_ext` 表，主体仍以 goim 为准 |
| PUT | `/conversation-ext/{conversationId}` | 写扩展属性 | 与 SDK 会话设置做合并策略 |
| POST | `/conversation-ext/batch` | 批量读扩展属性 | 会话列表 BFF 聚合 |
| GET | `/message-archive/search` | 长期归档检索 | 转正时落归档索引（ES/对象存储），不从 Mongo 直读 |
| POST | `/message-archive/export` | 合规导出 | 异步任务 + 下载 URL |
| POST | `/push/preferences` | 推送偏好/免打扰 | 与 im-push 策略合并 |
| POST | `/push/test` | 测试推送 | 仅管理端可用 |
| GET | `/report/reasons` | 举报原因字典 | 内容治理 |
| POST | `/report` | 举报提交 | 联动 goim 拉黑/审核 |

这些 B 档路径统一使用**不与 goim 重叠的命名**（`conversation-ext`、`message-archive`、`push`、`report`），确保未来转正时客户端无需改路径。当前这些路由**一律未注册**。

### 8.12 内部（✅ 独立端口，不在 `/biz-api/v1`）

| 方法 | 路径 | 端口 | 说明 | 状态 |
|---|---|---|---|---|
| GET | `/healthz` | 18181 | 存活 | ✅ |
| GET | `/readyz` | 18181 | 就绪（MySQL + Redis） | ✅ |
| GET | `/metrics` | 19191 | Prometheus | ✅ |

---

## 9. 关键流程

### 9.1 注册（✅ 已实现）与 IM 开通（✅ 已实现，含 outbox 补偿）

当前实际流程：

```
client → POST /biz-api/v1/account/register（X-Client-Platform 可选；X-Device-Id 必填；X-Client-Version 可选）
  handler:
    1. BindJSON + PlatformFrom + DeviceIDFrom + ClientVersionFrom + 注入标准 User-Agent/IP
  service:
    2. 校验登录名/密码/昵称/deviceId
    3. argon2id 计算密码哈希
    4. 事务：INSERT account_users → INSERT account_credentials → INSERT outbox_events(provision_im) → 创建会话（签发 access/refresh）→ upsert account_devices
    5. 会话上限检查（踢出旧会话）
    6. 写 Redis sess:active:{sid}
  response: {code:0,data:{user,token,refreshToken,...,sessionId,platform}}
```

当前 IM 开通：注册事务提交后仍同步调用一次 goim，同时由 outbox 兜底：

```
注册成功且 IM 已配置 → POST /user/user_register（admin token；1102 用户已注册视为成功）
  成功 → im_status=1，记录 synced_at，outbox 标记 done
  失败 → im_status=2（不影响注册结果），outbox 标记 failed 并按 2^attempts 分钟退避（上限 1h）
资料更新 → 同事务写 outbox_events(profile_sync) → POST /user/update_user_info（admin token，全量昵称/faceURL）
  成功 → outbox 标记 done；失败 → outbox 标记 failed 并按退避重试（IM 未 Ready 时直接退避）
cron 进程 → 每 im.outbox_scan_interval 扫描到期任务 → 重新调用 goim → 成功 done / 失败继续退避
client → POST /im/token → LoginWithToken
  未就绪（im_status != 1）→ 9002，也可调用 POST /im/retry 手动重试开通
```

同步调用保证正常路径立即 Ready；outbox 保证 goim 抖动或响应丢失时不丢开通，goim 抖动不影响账号注册。

### 9.2 令牌刷新（✅ 已实现）

```
client → POST /biz-api/v1/account/refresh {refreshToken}
  service:
    1. sha256(refreshToken) → 查 account_sessions.refresh_hash
    2. rotated_at 非空 → 判定重放 → 撤销整个 family（2005）
    3. 会话过期/已撤销 → 1002；账号冻结 → 2003
    4. 事务：MarkRotated(旧 sid) → 若已被并发轮换则按重放处理
              创建新会话（family_id 继承、rotated_from=旧 sid）
    5. 删除旧 sid 的 Redis 活跃标记；新 sid 写活跃标记，TTL=refresh_ttl
    6. 签发新 access（新 sid）
```

### 9.3 IM token 刷新（✅ 已实现：业务接口 + Web 客户端定时续期）

```
Web 客户端每 30s 检查一次：IM token 剩余 < 5 分钟 → POST /im/token（业务 access）
  → Redis 命中直接返回（写入时已扣除 10 分钟安全窗口）
  → 否则向 goim 换新并按剩余有效期回写缓存 → 返回
宿主 → SDK Client.updateToken(token, expireTimeSeconds)
业务 access 过期（1002/2004）→ axios 层单飞调用 /account/refresh 换新 access，随后重放原请求
```

SDK 本身没有宿主 token 回调；续期由客户端定时器驱动（`goim-web-chat` 的 `startImTokenRenewal`），因此不涉及 TokenProvider 改造。

### 9.4 头像上传与访问（✅ 已实现，公开读前缀待部署）

```
POST /files/presign {purpose:avatar} → fileId + objectKey + PUT URL
client ──直传──▶ RustFS
POST /files/{id}/complete → HeadObject 校验 size/mime → status=ready
PUT /profile/me {avatarKey: objectKey} → 落 account_users.avatar_key → outbox 同步 goim（faceURL=公开 URL）
GET /profile/me、GET /profile/users/{id}、POST /profile/batch → 返回 avatarUrl（稳定公开 URL）
```

`avatar_key` 仍只存对象 key（`public/avatar/...`），完整 URL 由 `storage.public_endpoint + bucket + key` 在读取时生成；
部署侧必须对 `public/` 命名空间开放匿名读，其他前缀仍只允许预签名访问；`PublicObjectURL` 会拒绝非 `public/` key，避免私有对象被误生成匿名地址。

### 9.5 聊天资源上传与访问（✅ 已实现，仅会话成员可见）

```
POST /files/presign {purpose:chat_image, conversationId:"si_<a>_<b>"} → fileId + objectKey(chat_image/<uid>/<uuid>.<ext>) + PUT URL
POST /files/multipart/presign {purpose:chat_file, conversationId:"g_<groupID>"} → 分片 URL（语音/视频/大文件）
client ──直传──▶ RustFS
POST /files/{id}/complete 或 multipart/complete → HeadObject 校验 size/mime → status=ready → FileView.url（空）
客户端在消息体只存 fileId；渲染前调用 GET /files/{id}/url 换取 15 分钟预签名 URL
```

- `chat_image`：仅图片，≤ 8MB，单文件 PUT；`chat_file`：图片/音频/视频/文档，≤ 8MB 单文件、> 8MB 走分片，最大 200MB。
- 上传必须绑定 `conversationId`：单聊 `si_<id1>_<id2>`（原样使用 goim 生成的 ID，服务端只校验不重排，owner 必须是一端）；群聊 `g_<groupID>`/`sg_<groupID>`（owner 必须在群，依赖 IM）。
- 对象落在私有命名空间，不再写入 `public/`；访问严格由服务端判定：owner、单聊对端、当前群成员；其余统一返回 1004。
- 群成员查询失败（IM 未配置/超时/非 0 码）返回 9002，fail closed；成功结果按群缓存 60s，避免一条消息多张图片反复远程调用。
- 每次渲染都应调用 `GET /files/{id}/url`，预签名最长 15 分钟；不要把 url 写入消息体或长期缓存。
- 历史 `conversation_id=''` 的聊天记录仅 owner 可换取 URL；已存在的 `public/chat_*` 对象不做批量搬迁（已外发 URL 无法撤销），由后续任务处理。

### 9.6 业务公告（M6，⏳ 规划中）

```
POST /admin/announcements
  → 写 notifications（站内）
  → outbox: topic=im.business.notification
  → worker: /msg/send_business_notification（admin token）
```

---

## 10. 非功能与安全基线

| 项 | 基线 | 当前状态 |
|---|---|---|
| 可用性 | 单实例可启动；多实例无状态；依赖失败快速失败并降级 | ✅ 单实例/无状态；降级仅有部分依赖错误码 |
| 时延 | 业务读 P99 < 100ms（不含外部依赖）；登录 P99 < 300ms | ⏳ 未压测 |
| 容量 | 首版按 1 万 DAU、1000 并发连接设计 | ⏳ 未验证 |
| 数据库 | 连接池 50/10；慢查询 200ms；每张表有主键与必要索引 | ✅ 配置与索引已落地 |
| 备份 | MySQL 每日全备 + binlog；RPO ≤ 5min，RTO ≤ 1h | ⏳ 部署侧 |
| 密钥 | 全部环境变量/K8s Secret；禁止进仓库、镜像、日志 | ✅ 生产 YAML 留空；dev 使用开发密钥 |
| 传输 | 全站 HTTPS/WSS；内部服务如跨网段走 TLS | ⏳ 部署侧 |
| 密码 | argon2id（m=64MB, t=3, p=4），禁止可逆存储 | ✅ |
| 越权 | 用户态接口按 `userID` 过滤；管理端独立 audience + 角色校验 | ✅ 账号接口按 userID 校验；管理端 ⏳ |
| 审计 | 管理端写操作 100% 落审计；保留 180 天 | ⏳ |
| 合规 | 注销冷却期 15 天；删除后对象与资料异步清理 | ✅（placeholder 模式） |

---

## 11. 里程碑拆分

> 每个里程碑以“可演示 + 可回归”为完成标准；不按人天估算。

### M0 M1 必需的工程骨架（✅ 已完成）

> 决策：跳过“契约全量铺开”和 B 档占位路由，只保留 M1 运行所必需的基础设施。

- 目录、`go.mod`、分层骨架、配置加载与校验、zap、统一响应/错误码、request_id、recovery、CORS、metrics、health、graceful shutdown、Makefile、Dockerfile、compose、最小 CI。✅
- 迁移框架与 `000001_account_init`（只建 `account_users`、`account_credentials`、`account_sessions`）。✅
- OpenAPI 只写实际存在的 operation；B/C 档只在设计文档中保留，不生成路由。✅ 已由 `api/openapi_test.go` 守护；暂未引入 codegen 工具链。
- 验收：`make run` 起服务；`/readyz` 200；`/metrics` 可抓；`go test ./...` 绿；空库迁移成功；镜像可构建。✅（`make dev` 不存在，使用 `make run` 或 `make build`）

### M1 账号与鉴权闭环（✅ 已完成，首版核心）

- 注册/登录/刷新/登出/会话列表/踢会话/改密；argon2id；JWT + 会话表 + Redis 活跃标记；登录/注册限流；refresh 轮换与重放检测。✅
- **只做 A 档账号域**：不实现资料/设备/配置/文件，不注册任何 B/C 档路由，不做管理端。✅
- 验收：多端登录（Web + 任一桌面形态）互不影响；refresh 轮换与重放检测有单测；连续失败触发锁定；错误码与响应格式统一；账号接口有最小 OpenAPI 契约。✅

### M2 IM 对接闭环（✅ 后端与 Web 客户端代码均已落地；端到端联调待环境）

- goim 客户端（admin token 缓存、错误归一）；user provisioning（同步开通 + 手动重试）；`/im/token`；`/im/status`；`/im/retry`；平台 ID 约定。
  - goim 客户端底座 + 注册开通 + token 兑换（Redis 缓存、IP 限流、缓存 fail-open）：✅ 已实现。
  - outbox 补偿 ✅：注册事务内写通用 `outbox_events`，同步结果落定状态；worker 按 2^attempts 分钟退避（上限 1 小时）自动重试，`/im/retry` 仍可手动触发。
- `goim-web-chat` 已改造（commit `cf49b14`）：移除 adminSecret，业务账号登录/注册 → `POST /im/token` → `loginWithToken`，`VITE_GOIM_PLATFORM_ID=5`；账号未开通（9002）时自动 `/im/retry` 后再兑换；IM token 剩余不足 5 分钟时自动续期；业务 access 过期自动 refresh 并重放请求。✅
- 代码层验收：`npm run build` 通过；产物中不存在 admin secret 值或相关环境变量，仅保留 SDK 可选的 `adminSecret` 空字段名（应用初始化从不赋值）。✅
- 运行时验收 ⏳：本机无 Docker，goim 联调地址 `192.168.241.128:18880/50001` 当前不可达，待联调环境恢复后补测“业务账号登录 → 收发消息 → 拉历史 → token 自动续期”。

### M3 资料 / 设备 / 客户端配置（✅ 代码闭环；联调验收待环境）

- `/profile`（最小）：✅ `GET/PUT /profile/me`、`POST /profile/batch`、`GET /profile/users/{userId}`；资料以 MySQL 为事实源，更新事务内写 `profile_sync` outbox，提交后即时同步 goim，失败按退避补偿；IM 账号未开通时由 worker 等待开通完成后再同步。头像当前存 `avatar_key`（对象 key），读取时解析为稳定公开 `avatarUrl` 供他人访问，IM 同步使用同一公开 URL。
- `/devices`：✅ `account_devices` + `GET /devices`、`DELETE /devices/{deviceId}`；设备随注册/登录自动登记，移除设备同时撤销该设备全部会话、清理 Redis 活跃标记，并调用 goim 按 `(platform, deviceID)` 踢下线、清除 IM token 缓存。
- `/client-config`：✅ `client_configs` + `GET /client-config`（版本化 ETag、304）、`GET /client-config/schema`；配置表缺失回退内置默认值。
- 验收：配置版本递增、304 生效、设备列表可踢出已由单测覆盖；改昵称/头像后另一客户端可见 ⏳ 待联调环境。

### M4 文件（头像 + 分片附件 + 聊天资源）+ 首版发布门禁（✅ 功能已完成，待联调）

- RustFS 预签名、complete 校验、访问 URL、头像配额、分片上传、孤儿清理；聊天图片/聊天文件绑定会话，仅会话成员可兑换短时 URL（✅）。
- 验收：头像全链路；大文件分片上传/合并/取消；超大/非法类型被拒；未 complete 的对象 24h 清理；聊天资源第三方返回 1004（单测已覆盖）。
- 当前进度：单文件（头像 5MB、聊天图片 8MB）、分片（8MB/片、≤200MB）、complete 二次校验、abort、软删、会话成员鉴权与对象回收（cron `file_object_cleanup`）均已实现（✅）；环境就绪后需联调头像/分片/聊天资源全链路。
- **首版门禁**：A 档功能已完成、Web 端 token 与文件链路已改造；剩余压测、回滚演练与联调验收。B 档未实现不影响发布。

### M5 上线加固（🚧 部分完成，压测/演练待环境）

- 压测（登录/会话/IM token）、Grafana 看板、告警、备份演练、发布/回滚手册、安全扫描。
- 验收：P99 达标；故障注入（goim/Redis 不可用）降级符合预期；回滚演练通过。

### M6 后续补齐（⏳ 按需，不动契约路径；建议顺序见 §15）

B 档域按实际业务需要选择转正，每次只转正一个域；**建议顺序见 §15**：

- 通知/公告/站内信 → 厂商推送（JPush/FCM）。
- 管理端登录 → 用户/会话/文件/配置/审计/统计。
- 会话扩展属性（`conversation-ext`）。
- 消息归档/检索（`message-archive`）。
- 推送偏好、举报与内容治理。
- 账号注销、OAuth/短信登录、多租户。

转正方式：补 service/repository 与 handler 实现，再补对应 OpenAPI operation；路径与 DTO 不变。

依赖关系：M0 → M1 → M2 为硬串行；M3/M4 可并行；M5 与 M4 收尾并行；M6 在首版发布后按 §15 的建议顺序推进。

### M6.1 注销同步 IM 与删除态对象回收（✅ 已实现，IM 采用 placeholder 模式）

#### 目标与边界

- 提供注销入口：立即下线并同步 IM，本地敏感数据在冷却期结束后物理清除。
- 冷却期默认 15 天（可配），期内账号不可登录、不可调用业务接口，保留数据用于审计与人工恢复。
- 删除态对象（用户主动删除、账号注销、过期未完成）统一由后台任务回收，保证「元数据已删但对象残留」可重试且不重复误删。
- 不引入第二套 ID：业务 `userID` 即 IM `userID`；不猜测 goim 未公开的接口语义。

#### 数据模型（已并入基线迁移 `000001_account_init` / `000005_file_objects` / `000006_file_conversation`）

| 表 | 变更 | 说明 |
| --- | --- | --- |
| `account_users` | 新增 `purge_at DATETIME(3) NULL` | 注销中账号的物理清除时间（UTC）；正常账号为 NULL |
| `account_users` | 新增 `KEY idx_status_purge (status, purge_at)` | 支撑 cron 扫描待清除账号 |
| `file_objects` | 新增 `object_deleted_at DATETIME(3) NULL` | 对象已回收时间；NULL 表示 `status=2` 但对象尚未确认删除 |
| `file_objects` | 新增 `KEY idx_status_object_deleted (status, object_deleted_at)` | 支撑回收任务扫描 |
| `file_objects` | 新增 `conversation_id VARCHAR(64) NOT NULL DEFAULT ''` 与 `KEY idx_conversation (conversation_id, status)` | 聊天资源绑定会话，支撑成员鉴权与审计 |
| `account_users.im_status` | 语义扩展 `3=已注销`（列类型不变） | 仅改注释与领域常量，不新增列 |

`status` 语义保持不变：`0 pending`、`1 ready`、`2 deleted`（元数据已删）。对象是否真正删除由 `object_deleted_at` 表达，避免用状态位混合表达两件事。

#### 注销链路

1. `DELETE /biz-api/v1/account`（Bearer 鉴权）：
   - 事务内 `MarkDeleting(userID, purgeAt)`：`WHERE status=1` 置 `3` 并写 `purge_at = now + deletion_cooldown`；条件更新失败返回冲突，重复注销幂等。同一事务 `Enqueue(userID, "purge_im_user", "{}")`。
   - 提交后：`RevokeAll(userID, now, 0)` 逐个 `Deactivate(sid)`，并按已撤销的 `sid` 逐个删除 IM token 缓存（直接 DEL，不使用 SCAN），返回 `{ "purgeAt": "..." }`。
   - 尽力即时同步：`imSync.Purge(ctx, user)`（不按 `im_status` 跳过，IM 用户不存在视为成功），成功/失败按入队返回的任务 ID `Settle`；失败不影响接口成功。
2. 冷却期内：`CanAuthenticate` 已对 `3/4` 拒绝；公开资料查询按 `status IN (3,4)` 过滤，避免已注销账号继续被他人看到。
   - 并发安全：登录/刷新在事务内用 `SELECT ... FOR UPDATE` 复核用户状态，与注销的 `MarkDeleting` 行锁串行化；会话激活后再次复核是否已被撤销，命中则回滚活跃标记并拒绝本次登录。
   - 资料更新仅允许 `status=1` 的账号；IM 同步前重新读取当前用户，账号进入注销后不再覆盖占位资料。
3. cron 任务 `account_purge`（默认 1h、单批 50）：
   - `ListDueForPurge(now, limit)`：`status=3 AND purge_at <= now`。
   - 每条在事务内 `MarkPurged`：`WHERE status=3` 置 `4`，同时清空 `nickname/avatar_key/bio`，`login_name` 改为 `~deleted_<id>` 释放原名（`~` 不在登录名字符集内，避免与真实用户名冲突，同时保留审计）。
   - 事务内删除 `account_credentials`、`account_devices` 与该用户 `account_sessions`；对 `file_objects` 执行 `MarkDeletedByUser`（`status<>2` → `2`），对象交给文件回收任务。
   - 单条失败只记日志并继续，下一轮重试；`MarkPurged` 的条件更新保证多实例下只执行一次。

#### IM 同步语义

- 新增 outbox action `purge_im_user`，由 `internal/job/im` 的 worker 处理：
  - IM 未启用：`RunDue` 直接跳过；`im_status=3(已注销)` 直接 `MarkDone`，其余状态一律尝试占位同步（本地 pending/failed 不能证明 IM 侧没有投影）。
  - 当前固定使用 **placeholder 模式**：调用 `UpdateUserInfo` 写入占位资料（昵称「已注销用户」、`faceURL` 空），成功后把 `im_status` 置 `3` 并 `MarkDone`。该方式只依赖现有 `update_user_info` 接口，幂等可重放。
  - 真删（goim 提供删除接口后）再评估新增 `delete` 模式；当前不引入 `im.purge_mode` 配置，避免为未就绪接口预埋开关。
  - 失败走既有指数退避，`last_error` 落 `outbox_events`，可在 `/im/status` 与日志中观测。
- IM token 缓存按会话（sid）存放，注销请求即按已撤销会话逐个清除，冷却期内无法再换取新 token。

#### 删除态对象回收

回收任务沿用 `file_object_cleanup`，改为两阶段：

1. 过期 pending：`ListExpiredPending` → `MarkDeletedIfPending`（与 complete 竞争的原子保护保持不变）→ 有 `upload_id` 走 `AbortMultipartUpload`，否则 `DeleteObject`。
2. 已删待回收：`ListDeletedObjects`（`status=2 AND object_deleted_at IS NULL`）→ `DeleteObject`（分片残留先 abort）。
3. 对象回收成功（含 `IsNotFound`）后 `MarkObjectDeleted(id, now)`（条件为 `status=2 AND object_deleted_at IS NULL`）；失败保留 NULL，下一轮重试并计入 `failed` 指标。
4. 用户主动删除：`Service.Delete` 软删成功后同步删除对象，成功即写 `object_deleted_at`；失败交给任务重试（现有行为不变，只是补上成功标记）。

配套仓储端口（`internal/domain/file/repository.go` 与 `internal/repository/file/file.go`）：

- `ListDeletedObjects(ctx, limit)`
- `MarkObjectDeleted(ctx, id, at)`
- `MarkDeletedByUser(ctx, userID, at) (int64, error)`

#### 幂等与并发

- `MarkDeleting` / `MarkPurged` / `MarkObjectDeleted` 全部使用条件更新，返回值决定是否继续，天然支持多实例与重复调用。
- 注销与 complete 竞争：`MarkReady` 仅接受 `status=0`，注销流程不触碰 pending 记录的 `ready` 转换；对象删除幂等，S3 删除不存在的 key 视为成功。
- 开通/资料同步/注销占位统一经 Worker 的用户级 Redis 锁串行化，避免 outbox 补偿与同步调用交错写 IM；锁键为 `<redis.key_prefix>:<env>:lock:im:user:<userID>`，`lock` 段与其他业务键隔离。
- `Settle` 按 `Enqueue` 返回的任务 ID 落定；`MarkDone`/`MarkRetry` 只允许 pending/failed 迁移，已完成任务不会被迟到的失败重新打开。
- 注销占位不按 `im_status` 提前跳过：本地 pending/failed 也可能是“注册成功但响应丢失”；`Purge` 把 IM 返回的 1101（用户不存在）视为成功。
- 开通/资料同步在锁内重读用户状态，已注销则跳过；`Provision` 回写 Ready 失败会返回错误，交由 outbox 重试而不是长期停留在 pending/failed。

#### 配置

```yaml
account:
  deletion_cooldown: 360h   # 注销冷却期，默认 15 天
  purge_interval: 1h        # 待清除账号扫描间隔
  purge_batch_size: 50      # 单批处理数
```

启动校验：`deletion_cooldown > 0`、`purge_interval > 0`、`purge_batch_size > 0`。IM 注销固定走 placeholder，不新增配置项。

#### 涉及改动清单

| 层 | 文件 |
| --- | --- |
| 迁移 | `migrations/000001_account_init.up.sql`（`purge_at` 与索引）、`migrations/000005_file_objects.up.sql`（`object_deleted_at` 与索引） |
| 领域 | `internal/domain/account/{user,repository}.go`（`PurgeAt`、`MarkDeleting`、`ListDueForPurge`、`MarkPurged`）；`internal/domain/file/{file,repository}.go`（`ObjectDeletedAt` 与新方法） |
| 仓储 | `internal/repository/account/{user,credential,session,device}.go`；`internal/repository/file/file.go` |
| 服务 | `internal/service/account/deletion.go`；`internal/service/file/service.go`（删除后写标记） |
| 任务 | `internal/job/account/purge.go`、`internal/job/im/worker.go`（`Purge` 与 `purge_im_user` 分支）、`internal/job/file/cleanup.go`（第二阶段） |
| 接入 | `internal/handler/account`、`internal/handler/routes.go`、`internal/app/{app,cron}.go`、`internal/types/account.go`（`DeleteAccountResp`） |
| 客户端 | `internal/service/ports/im.go`（`IMTokenCache.Delete`）；placeholder 复用既有 `UpdateUserInfo`，未新增 goim 删除接口 |
| 文档/契约 | `api/openapi.yaml`、`api/apifox.json`、`etc/{base,dev,prod}.yaml`、`docs/FRONTEND_INTEGRATION.md` |

#### 测试与验收

- 单测：注销置 `3` 与 `purge_at`、重复注销幂等、会话全部撤销且 Redis 标记清除、注销后登录返回账号不可用、公开资料不可见。
- 任务：到期账号置 `4`、凭证/会话/设备删除、`login_name` 改名、文件批量置 `2`、outbox 只入队一次；重复执行无副作用。
- IM：`purge_im_user` 成功置 `im_status=3`；失败按退避重试；IM 未启用/未 Ready 直接完成（未 Ready 表示 IM 侧没有投影）。
- 文件回收：deleted 且对象未删 → 删除对象并写 `object_deleted_at`；删除失败保留 NULL 并重试；`complete` 竞态不误删；`IsNotFound` 视为成功。
- 验收：注销 → 15 天（可用测试配置缩短）→ 账号数据与对象全部清除；`SELECT ... status=2 AND object_deleted_at IS NULL` 长期为 0。

#### 实施顺序

1. 迁移与领域/仓储（含条件更新单测）
2. 文件回收第二阶段 + `Service.Delete` 标记
3. 注销接口与会话/缓存清理
4. `account_purge` cron 与文件批量置删
5. `purge_im_user` outbox 与 placeholder 模式
6. OpenAPI/前端文档、联调清单补充

---

## 12. 风险与待决策

| # | 风险/决策 | 影响 | 建议 |
|---|---|---|---|
| 1 | 前端 adminSecret 已泄露（立项取证，待核实） | 任意 userID 可被签发 IM token | 立即轮换；上线前删除所有 `VITE_*SECRET`；CI 加 secret 扫描 |
| 2 | goim 用户投影与业务账号双存储（同一 userID） | 资料不一致 | 业务为唯一写入口；goim 只读投影；同步失败可观测、可重放；不做 ID 映射 |
| 3 | goim 无 refresh token | 长连接掉线后需重新登录 | 业务侧提前 10 分钟换新；SDK TokenProvider 兜底 |
| 4 | IM token 频繁换发触发多端踢出 | 用户被意外下线 | 业务按会话（sid）缓存，同一会话内复用；禁每次请求都换 |
| 5 | 平台 ID 传错 | 会话/推送串平台 | 服务端按 `X-Client-Platform` 固化；Web=5（已实现默认值） |
| 6 | 业务 API 与 SDK 响应语义不同 | 前端拦截器误判 | 业务统一 HTTP 200 + body `code`；SDK 通道同样 200；封装独立 fetch 客户端 |
| 7 | 多租户 | goim 侧仍是设计稿 | 首版单租户；配置表带 `app_id`，用户表不引入 tenant |
| 8 | 桌面端形态未定 | 不影响业务后端方案 | 方案保持形态无关：只依赖 HTTP/WS 与平台 ID；安全存储、系统通知、安装包由客户端决定 |
| 9 | 管理后台前端范围 | 影响后续排期 | 首版不交付；后续按需单独排期 |
| 10 | 消息检索需求边界 | 可能导致复制消息数据 | 首版用 goim `/msg/search_msg`；确有全文检索需求再建归档索引 |

### 12.1 已确认决策

1. **业务 userID 直接复用为 IM userID**，不建映射表、不设 `im_user_id` 字段、不生成第二套 ID。
2. **桌面端形态待定**，本方案不绑定 cgo 原生壳或 Electron/Tauri；只约束 HTTP/WS 协议、platformID 与安全存储能力由客户端自证。
3. **首版只做 A 档**；B 档只在文档保留契约，不实现、不注册路由、不排转正优先级。
4. **账号主键使用数据库自增 BIGINT**（对前端与 IM 下发时转字符串），与蓝图早期设想的 UUIDv7 主键不同；新表沿用此约定，避免同库混用两套 ID 规则。

### 12.2 开放项（不阻塞当前开发）

- 桌面端具体技术形态：进入 M2/M3 联调前由客户端团队决定，业务后端无需改动。
- B 档转正顺序：首版发布后按实际需求决定，本文不预设。
- 管理后台 UI 范围：接口与页面解耦，后续单独评估。

---

## 13. 开发落地清单（Definition of Done）

- [x] ✅ `goim-business` 骨架可启动，配置缺失 fail-fast。
- [x] ✅ 迁移可在空库一键建表，生产不使用 AutoMigrate。
- [x] ✅ M1：注册/登录/刷新/登出/会话列表/踢会话/改密有单测；refresh 轮换与重放检测通过。
- [x] ✅ M1：多端登录互不影响，超限踢最旧，登出/踢出即时生效。
- [x] ✅ M1：`userID` 即 IM userID，注册流程原样写入，无映射层（IM 下发待 M2）。
- [x] ✅ M1：统一错误码与响应格式覆盖所有账号接口；敏感字段不落日志。
- [x] ✅ M1：账号接口在最小 OpenAPI/代码中可查；`api/openapi.yaml` 已覆盖 7 个账号、3 个 IM、4 个资料、2 个设备与 2 个配置 operation。
- [x] ✅ `/healthz`、`/readyz`、`/metrics` 已独立端口暴露。
- [x] ✅ 日志字段规范落地，request_id 贯通；`X-Request-ID` 回写。
- [x] ✅ 登录/注册限流可配置，限流实现已落地（防刷用例已补：`internal/middlewares/ratelimit_test.go`）。
- [x] ✅ M2：`/im/token` 有 Redis token 缓存（按 userID+platform、TTL 扣 10 分钟）、IP 限频、依赖失败降级；`/im/status`、`/im/retry` 已注册。
- [x] ✅ M2：IM 开通 outbox 由独立 `cmd/cron` 进程（`robfig/cron/v3` 调度）周期扫描，失败按 2^attempts 分钟退避（上限 1 小时）；Redis 锁保证多实例互斥。
- [x] ✅ M2+：Web 聊天室已移除 adminSecret，平台 ID 改为 5，登录走业务 token。
- [x] ✅ M3：设备、客户端配置、资料最小闭环路由与单测已落地。
- [x] ✅ M4：文件单文件/分片、complete 校验、聊天资源会话鉴权、软删与对象回收已落地。
- [ ] ⏳ A 档收尾：`PUT /profile/me/extended`、端到端联调、压测与回滚演练。
- [ ] ⏳ outbox 积压指标与告警。
- [x] ✅ 镜像可构建；迁移入口已提供（`bin/migrate up|down|version`）。
- [ ] ⏳ 迁移 Job 与发布顺序写入 runbook。
- [ ] ⏳ 后续域（通知/管理端/会话扩展/归档/推送偏好/举报）只保留契约，不注册路由。
- [ ] ⏳ B 档转正的每个域补齐越权测试与审计（管理端写操作 100% 落审计）。

---

## 14. 实际执行顺序与当前状态

已确认跳过 M0 的“契约全量铺开”和 B 档占位路由，只落地 M1 运行必需的骨架。实际执行记录：

1. **骨架（✅ 已完成）**：模块与分层、配置加载/校验、zap、统一响应与错误码、request_id、recovery、CORS、metrics、health、优雅启停、迁移框架、compose、最小 CI。
2. **账号域纵切（✅ 已完成）**：`account_users` / `account_credentials` / `account_sessions` 迁移 → 仓储 → 注册 → 登录 → 签发 access/refresh → 刷新轮换 → 登出/踢出 → 改密。
3. **安全与多端（✅ 已完成）**：argon2id、refresh 哈希与重放检测、Redis 活跃会话、每用户/每平台会话上限、登录/注册限流、登录失败锁定。
4. **验收（✅ 已完成）**：`go test ./...` 全绿；空库迁移成功；curl 跑通注册→登录→刷新→登出；多端会话互不影响；日志无敏感字段。
5. **M2 IM 对接（✅ 已完成）**：goim 客户端、注册同步开通与手动重试、IM 开通 outbox 与后台补偿、`/im/token`（Redis 缓存 + IP 限流）、`/im/status`、`/im/retry` 已完成；Web 客户端已改为业务账号登录 + `LoginWithToken`。
6. **M3 资料 / 设备 / 客户端配置（✅ 已完成）**：资料最小闭环与 `profile_sync` outbox、`account_devices` 与 `/devices`、`client_configs` 与 ETag/304。
7. **M4 文件（✅ 功能完成）**：单文件与分片预签名、complete 二次校验、聊天资源会话绑定与成员鉴权、软删、pending 过期与删除态对象回收。

未包含（⏳ 后续）：B 档路由（通知/推送、管理端、关系链风控）、资料扩展字段、端到端联调/压测/回滚演练。A 档其余能力均已注册路由并有迁移与单测。

代码不自动提交，提交时机与粒度由用户决定。

---

## 15. 后续开发计划（2026-11-27 基线）

> 排序原则：先把 A 档“可发布、可运维”闭环，再按用户可见价值逐个转正 B 档；每次只转正一个域，保持“契约不变、补实现”的方式。

### 15.1 P0：A 档收尾与发布门禁

| # | 事项 | 范围 | 验收标准 |
|---|---|---|---|
| P0-1 | 资料扩展字段 | `PUT /profile/me/extended`（地区/性别/签名/自定义 JSON），补迁移与契约 | 字段可读写；越权与长度校验；OpenAPI/Apifox 同步 |
| P0-2 | 端到端联调 | 业务登录 → `/im/token` → `LoginWithToken` → 收发消息 / 拉历史 / 资料与头像 / 设备踢出 | Web 与桌面各跑通一遍；9002 降级可恢复 |
| P0-3 | 发布门禁 | 压测（登录、IM token、文件签名）、故障注入（MySQL/Redis/goim/RustFS）、回滚演练 | P99 达标；降级符合预期；runbook 可执行 |
| P0-4 | 运维可观测 | outbox 积压/失败指标与告警、文件回收任务指标、迁移 Job 与发布顺序 | 看板与告警上线；迁移步骤写入 runbook |
| P0-5 | 历史兼容 | 存量 `file_objects.purpose=chat_*` 且 `conversation_id=''` 的访问策略说明与清理脚本 | 文档明确；脚本可重复执行 |

### 15.2 P1：B 档第一批转正（建议顺序）

1. **通知 / 公告 / 站内信**（建议首个）
   - 依赖：已有 `account_devices.push_token` 预留、outbox 补偿机制、goim 投递能力。
   - 范围：站内信列表/已读、公告、系统通知模板；厂商推送（JPush/FCM）先做接口与开关，不阻塞站内信。
   - 验收：通知可落库、可分页、可标记已读；推送失败可重试且不重复；免打扰/折叠策略可配置。
2. **管理端登录 + RBAC + 审计**
   - 依赖：独立 audience 的管理员 JWT、角色表、审计表。
   - 范围：管理员登录/登出、用户查询与冻结、会话踢出、文件查询与删除、配置写入、审计查询。
   - 验收：管理端写操作 100% 落审计（谁/何时/对谁/动作/request_id）；越权用例覆盖；审计保留 180 天。
3. **配置管理写接口**
   - 在管理端 RBAC 之后开放 `client-config` 写入与版本发布，替代运营 SQL。

### 15.3 P2：按业务需要评估

| 域 | 触发条件 | 备注 |
|---|---|---|
| 会话扩展属性（`conversation-ext`） | 产品需要置顶分组/标签/备注 | 仍以 goim 会话为权威，业务只存扩展属性 |
| 消息归档 / 检索 | 管理端检索或合规导出 | 优先复用 goim `/msg/search_msg`，确有全文需求再建索引 |
| 关系链风控 / 举报 / 拉黑联动 | 出现内容治理诉求 | 与 goim 群/好友关系联动，避免双写 |
| OAuth / 短信登录 / 2FA | 增长或安全合规要求 | 预留 `account_identities`，不引入第二套 userID |
| 多租户 | goim 多租户改造落地后 | 当前单租户；配置表已留 `app_id`，用户表不引入 tenant |

### 15.4 不建议现在做的事

- 为 B 档注册占位路由（`9003`）或提前引入 Kafka/独立推送服务；
- 在业务侧复制好友/群/消息数据（C 档边界不破）；
- 用业务库承担 IM 消息存储或全文检索；
- 在没有联调环境前继续横向铺新域——先把 P0 的联调与门禁跑通。

