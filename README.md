# QQ-SDK

QQ 官方机器人接入层 SDK（Go）：零业务依赖、可整体拆卸替换。只做 QQ 单聊 + 群聊（频道域不支持）。

## 能力总览

**接入**

| 能力 | 明细 |
|---|---|
| 通道 | `NewWS`（心跳判活 / 自动重连 / 关闭码三分类）、`NewWebhook`（`WebhookHTTPHandler` 交给业务路由）、`New` + `Config.Transport`（自备通道） |
| 鉴权 | `access_token` 自动获取与刷新（提前 90s、串行、401 重取一次） |
| 重试 | 仅服务端内部错误（HTTP 5xx / `err_code` 50000000–59999999）自动重试：幂等请求指数退避（`base×2^(n-2)` + 0~20% 抖动，有 `Retry-After` 则遵守并封顶 30s）；token 失效（401 / 40011027）换票重试一次；429 等其它错误不自动重试。非幂等 POST（发消息）默认不重发，避免重复投递（可配 `RetryNonIdempotent`） |
| 配额 | 三层本地拦截：群 60 QPM / 单聊 10 QPS / 单关系 20 QPM，另加每目标每日 1000 条 |
| 错误 | `apierr.APIError` 按官方 `err_code` 解析，判定 `IsDuplicate / IsExpired / IsAnchorRejected / IsAuth / IsRateLimited / IsRecalledByOther / IsRecalledBySelf / IsTokenInvalid / IsServerError / IsRelationInvalid / IsDailyLimitExceeded` |

**消息**

| 能力 | 入口 |
|---|---|
| 文本 / Markdown / 模板 / 图文卡片 / 富媒体 | `NewText` `NewMarkdown` `NewMarkdownTemplate` `NewCard` `NewMedia`（源包 `send.New*`，`qqbot` 门面同签名重导出） |
| 键盘按钮（含 Modal）、@全体、引用回复 | `.Keyboard` `.Reference` `.ReplyTo` `.ReplyToEvent` |
| 序号去重、唤醒、图片校验 | `.Seq` `.IsWakeup` `.ForceVerifyImageResource` |
| 自动建议（仅单聊） | `.Suggest(...)`（文本 / Markdown 消息，≤3 条、每条 ≤20 字）；流式用 `StreamConfig.SuggestPrompts`、`FinishWithSuggest` 或 `SuggestGenerating`（状态 11/20） |
| 发送 / 撤回 / 流式（仅单聊）/ 按钮回应 / 输入中状态 | `Send` `SendReply` `Recall` `StartStream` `Interact` `InputNotify` |

**群与素材**

| 能力 | 明细 |
|---|---|
| 群信息与禁言 | `GetGroupInfo`（含 `union_group_openid` / `owner_openid`）`ListGroupAnnounces`（含 `ListGroupAnnouncesAll` 自动翻页）`GetGroupBotState`（含 `admin_permissions`）`GetGroupRestrictSetting` `SetGroupMemberMute`（≤20 人/次，≤30 天） |
| 成员与黑名单 | 列表（含 `All`）、详情、批量移除（≤20，可同时拉黑）、黑名单增删 |
| 入群审批 | 申请列表（`ListJoinRequests`，≤50）、`ReviewJoinRequest`（approve / decline + 拉黑） |
| 自动审批策略 | 策略增删改查、全量扫描、白名单（≤1 万/次，`All` 自动分批） |
| 富媒体与素材 | 直传 / 分片（`PrepareUpload` → `FinishPart` → `MergeUpload`）、`PrepareMaterial` / `PutMaterial` / `CompleteMaterial`、`media-images` 增删查 |

**面板、菜单与机器人**：`ListPanels`（含 `ListPanelsAll`）/ `GetPanel` / `CreatePanel` / `UpdatePanel` / `DeletePanel` / `UpdatePanelTargets`；`GetMenu` / `PutMenu`（全量覆盖）/ `DeleteMenu`；`Me` / `GenerateURLLink`。

**用户**：`GetUserInfo`（用户名 / 头像 / 是否接收主动推送 / 跨应用 openid，10 QPS；非好友返回 40184001）。

**事件（18 种）**：`C2C_MESSAGE_CREATE` `C2C_MSG_RECEIVE` `C2C_MSG_REJECT` `GROUP_AT_MESSAGE_CREATE` `GROUP_MESSAGE_CREATE` `GROUP_ADD_ROBOT` `GROUP_DEL_ROBOT` `GROUP_MEMBER_ADD` `GROUP_MEMBER_REMOVE` `GROUP_JOIN_REQUEST`（含 `auto_approved.strategy_id`）`FRIEND_ADD` `FRIEND_DEL` `SUBSCRIBE_MESSAGE_STATUS` `INTERACTION_CREATE` `GROUP_BOT_PROACTIVE_MSG_CHANGE` `GROUP_BOT_RECV_SCOPE_CHANGE` `GROUP_MEMBER_ROLE_CHANGE` `GROUP_BOT_PERMISSION_CHANGE`。`GROUP_MSG_RECEIVE` / `GROUP_MSG_REJECT` 已于 2026-12-18 下线并合并至 `GROUP_BOT_RECV_SCOPE_CHANGE`。消息事件 `Sender` 携带头像与群内昵称，群事件带 `UnionGroupOpenID`；4 类群机器人状态/权限变更事件统一解析到 `Event.GroupBotChange`。

## 设计取舍

- **零业务依赖**：除标准库外仅 WS 阶段引入 `gorilla/websocket`；配置、日志、凭证存储全由使用方注入。
- **类型安全入口**：三种构造器对应三种接入形态（`New` 纯 REST / 自定义 Transport、`NewWS`、`NewWebhook`）；`WSConfig` / `WebhookConfig` 只含用户可配项，`Config` 不再承载 Mode 与互斥选项；互斥组合（如 `NewWS` 同时带 `Config.Transport`）由构造器返回错误。
- **单包门面**：常用类型、枚举与构造函数在 `qqbot` 包重导出（源定义在 `core/*`，仍可直接 import）；内置 WS / Webhook 实现在 `internal/`，用 `WSConfig` / `WebhookConfig` 定制；自定义通道实现 `qqbot.Transport`。
- **命名约定**：查询 `GetXxx`（单资源）/ `ListXxx`（分页）+ `ListXxxAll`（自动翻页）；写 `CreateXxx` / `UpdateXxx` / `DeleteXxx` / `SetXxx`；消息构造统一 `NewXxx`。
- **配额在本地拦**：超限直接返 `apierr.ErrThrottledLocal`，不消耗平台侧的惩罚额度。
- **失败语义可判**：重复消息、锚点过期、限流、鉴权失效各有判定方法，不用比对字符串。
- **锚点显式传**：被动回复的 `msg_id` / `event_id` 二选一不猜；`SendReply` 在锚点被拒时自动降级。4 类群机器人状态/权限变更事件中 `GROUP_BOT_RECV_SCOPE_CHANGE` 可作群消息 `event_id` 锚点，其余 3 类无可回复锚点。
- **被动规则不本地计数**：官方口径为 60 分钟有效期；群聊每条 5 次（机器人开发者为群主/管理员时 50 次），群的 `msg_id` 可私聊回复发送者且与群内回复共用次数。SDK 不拦 passive 次数，超限错误由 `APIError` 判定。
- **返回值跟随平台**：写接口按平台响应各返 `error` / `(int, error)` / `(*T, error)`（如菜单/面板带 version、审批返回策略状态），不强行统一以免丢信息；错误统一为 `*apierr.APIError`，可用 `Is*` 方法判定。

## 包结构

依赖只允许向下，无横向回环；叶子包不引用同模块其它包。

```
qqbot/                        门面：New / NewWS / NewWebhook / Run / Events / Close + 类型与常量重导出
core/api/                     REST 调用（含配额、限次、401 换票）与请求/响应 DTO
core/event/                   事件解析与事件模型（Event / Scene / 锚点）
core/send/                    出站消息构造与校验（零依赖叶子）
core/transport/               通道契约：Transport / Shard / Session / SessionStore / 通道错误值
internal/transport/ws/        内置 WebSocket 实现（心跳/重连/Resume；模块外不可 import）
internal/transport/webhook/   内置 Webhook 实现（验签/ACK/队列/去重；模块外不可 import）
core/apierr/                  平台错误码与判定（叶子）
core/token/                   access_token 存储接口与内存实现（叶子）
core/qqtypes/                 平台公共类型：intents / 权限项 / 公共解析（叶子）
core/version/                 版本号与 UA（叶子）
```

## 安装

```bash
go get github.com/kissqianfu/QQ-SDK
```

构建工具链要求 **Go ≥ 1.27.4**：`GO-2026-6859`（1.27.3 及之前 stdlib `net/http.MaxBytesReader` 头部竞态，
可打崩 HTTP/1 server）只在标准库侧修复，webhook 回调路径会用到该方法，SDK 代码层无法规避。

## 版本

版本只由 git tag 表达（`vX.Y.Z`），源码内不落版本文件：`version.Version()` 从构建元数据取值
（即 `go.mod` 里钉的 tag，仓库内直跑为 `devel`），请求头 UA 由 `version.UserAgent()` 给出（`qqbot-sdk/<版本>`）。

## 最简用法

```go
// 内置 WebSocket 通道（心跳/重连/Resume 由 SDK 管理）；仅需标准库 + qqbot 一个包
c, _ := qqbot.NewWS(qqbot.Config{
    AppID: appID, AppSecret: appSecret,
}, qqbot.WSConfig{}) // WSConfig 可留空：默认订阅群成员/群单聊消息/互动事件

go func() {
    for ev := range c.Events() {
        if ev.Type == qqbot.GroupAtMessageCreate {
            _, _ = c.Sender().Send(ctx, qqbot.Target{Scene: ev.Scene, ID: ev.TargetID},
                qqbot.NewText("hi").ReplyTo(ev.MsgID, 1))
        }
        if ev.Type == qqbot.InteractionCreate {
            // 按钮必须回应；回消息用 SendReply（锚点被拒自动降级）
            _ = c.Sender().Interact(ctx, ev.InteractionID, qqbot.InteractOK)
        }
    }
}()
go c.Run(ctx) // 阻塞到 ctx 取消 / Close

// 或内置 Webhook 通道：把回调处理器挂到业务路由（SDK 不替业务起 server）
wh, _ := qqbot.NewWebhook(qqbot.Config{AppID: appID, AppSecret: appSecret}, qqbot.WebhookConfig{})
mux.Handle("/callback", wh.WebhookHTTPHandler())
```

`c.Sender()` 返回 `*qqbot.APIClient`（即 `*api.Client` 的别名），上面表里的 REST 能力都在它上面。
纯 REST 或自定义通道用 `qqbot.New(qqbot.Config{...})`（自定义通道放 `Config.Transport`，实现 `qqbot.Transport`）。

## 破坏性变更（公共面重构）

0.x 阶段按约定升次版本（本次对应 v0.18.0）。仅影响直接使用旧名/旧路径的代码；协议语义与底层行为不变。

| 旧 | 新 |
|---|---|
| `qqbot.Config{Mode: qqbot.ModeWS}` | `qqbot.NewWS(cfg, qqbot.WSConfig{})` |
| `qqbot.Config{Mode: qqbot.ModeWebhook}` | `qqbot.NewWebhook(cfg, qqbot.WebhookConfig{})` |
| `Config.WSOptions` / `Config.WebhookOptions` | `WSConfig` / `WebhookConfig`（不再出现 `Token` / `AppID` / `OnEvent` 等门面回填字段）；原 `WSOptions.HTTP` 独立覆盖取消，统一用 `Config.HTTP`；`WSOptions.Dialer` → `WSConfig.Dialer` |
| `WebhookHTTPHandler() *webhook.Handler` | `WebhookHTTPHandler() qqbot.WebhookHandler`（`http.Handler` + `Acknowledged` / `Dropped` / `DroppedByType` / `PublicKey` / `Close`） |
| `core/transport/ws`、`core/transport/webhook` 包 | `internal/transport/ws`、`internal/transport/webhook`（模块外不可 import；改用 `NewWS` / `NewWebhook` 或自定义 `Transport`）；原直连 `ws.New` / `(*ws.Transport).GatewayBot` 无门面替代（`WSConfig.GatewayBot` 仍会拉取并记录分片建议与 session 限额） |
| `ws.SessionStore` / `ws.Session` / `ws.ErrTerminalClose` / `ws.DefaultGatewayEndpoint` | `qqbot.SessionStore` / `qqbot.Session` / `qqbot.ErrTerminalClose` / `qqbot.DefaultGatewayEndpoint`（定义在 `core/transport`） |
| `ws.DefaultIntents` / `ws.IntentGroupMemberEvent` / `ws.IntentGroupAndC2CEvent` / `ws.IntentInteraction` | `qqbot.*`（定义在 `core/qqtypes`）；已弃用的 `ws.IntentGuilds` / `ws.IntentGuildMembers` 删除 |
| `webhook.SignatureHeader` / `webhook.TimestampHeader` / `webhook.AppIDHeader` / `webhook.EventMeta` | `qqbot.SignatureHeader` / `qqbot.TimestampHeader` / `qqbot.AppIDHeader` / `qqbot.WebhookEventMeta` |
| `send.Text` / `Markdown` / `Media` | `send.NewText` / `NewMarkdown` / `NewMedia`（`qqbot` 门面同名重导出）；`send.NewMemorySeq` → `qqbot.NewMemorySeq` |
| `PermissionTypeAll` / `PermissionTypeGroupAdmin`（语义错误的历史别名） | `PermissionTypeSpecifyUser`（0）/ `PermissionTypeAdmin`（1）/ `PermissionTypeEveryone`（2）/ `PermissionTypeRole`（3） |
| `api.GroupInfo` / `GroupBotState` / `GroupAnnounces(All)` / `GroupRestrictSetting` / `GroupMemberInfo` / `JoinRequestList` / `ApprovalJoinRequest` / `PanelDetail` / `UserInfo` / `MaterialPrepare` / `MaterialPut` / `MaterialComplete` / `UploadPrepare` | 方法改名：`GetGroupInfo` / `GetGroupBotState` / `ListGroupAnnounces(All)` / `GetGroupRestrictSetting` / `GetGroupMemberInfo` / `ListJoinRequests` / `ReviewJoinRequest` / `GetPanel` / `GetUserInfo` / `PrepareMaterial` / `PutMaterial` / `CompleteMaterial` / `PrepareUpload` |
| `api.JoinRequest` / `api.VerifyInfo` / `api.VerifyQA`（与事件包重名） | `api.JoinRequestRecord` / `api.JoinVerifyInfo` / `api.JoinVerifyQA`；`qqbot.JoinRequest` / `qqbot.VerifyInfo` / `qqbot.VerifyQA` 为事件侧类型 |
| `api.JoinApplySelf` / `api.JoinApplyInvited` | `event.JoinApplySelf` / `event.JoinApplyInvited`（`qqbot` 门面同名重导出） |

## 协议对齐（2026-12-18 ~ 2026-12-25 官方更新）

- **2026-12-18 自动建议**：单聊文本/Markdown 与流式消息支持 `suggest_prompt`（最多 3 条、每条最多 20 字、不能为空）；SDK 侧 `send.Message.Suggest`、`api.Send` 本地校验单聊与条数长度，流式支持状态 11（生成中）/20（完成并携带建议）。
- **2026-12-18 事件下线**：`GROUP_MSG_RECEIVE` / `GROUP_MSG_REJECT` 已下线并合并至 `GROUP_BOT_RECV_SCOPE_CHANGE`，群消息 `event_id` 锚点改由 `GROUP_BOT_RECV_SCOPE_CHANGE` 承担；`qqbot.GroupMsgReceive` / `qqbot.GroupMsgReject` 常量删除。
- **2026-12-18 错误处理与重试**：仅 `err_code` 50000000–59999999（服务端内部错误）与 `40011027`（刷新凭证后）可重试；SDK 已按此调整（429 不再自动重试，退避改为指数退避 + 抖动），并补充 `IsTokenInvalid / IsServerError / IsRelationInvalid / IsDailyLimitExceeded`。
- **2026-12-23 频道日程下线 / 2026-12-18 频道公告接口下线**：本 SDK 仅支持群聊与单聊，未封装频道域接口，无需变更。
- **2026-12-25 错误码描述优化**：文档性更新，SDK 不依赖错误 `message` 文案，已按最新错误码表补充判定方法。

## 开发

本地最小闸：

```bash
go build ./... && go vet ./... && go test -race ./...
```

建议本地再跑 `gofmt -l .`（应无输出）、`staticcheck ./...` 与 `govulncheck ./...`。
本机低于 `1.27.4` 时 `govulncheck` 会报上文的 `GO-2026-6859`，属工具链问题、非 SDK 代码问题。
