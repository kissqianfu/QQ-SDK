// Package qqbot 是 QQ 官方机器人接入层 SDK 门面：装配接入通道（内置 WS / Webhook 或自定义 Transport）、
// 启动与收尾，并重导出常用事件 / 消息 / DTO 类型，最小用例只需 import qqbot。
//
// # 构造入口
//
//   - New(cfg)：纯 REST（仅用 Sender），或由 cfg.Transport 提供自定义接入通道；
//   - NewWS(cfg, WSConfig{})：内置 WebSocket 通道（心跳 / 重连 / Resume）；
//   - NewWebhook(cfg, WebhookConfig{})：内置 Webhook 回调通道（处理器经 WebhookHTTPHandler 获取）。
//
// # 模块地图（包依赖只允许向下，禁止横向回环）
//
//	qqbot（门面）
//	├─ core/      api（REST）/ event（事件解析）/ send（出站构造）/ transport（通道契约）
//	│             / apierr（错误码）/ token（凭证）/ qqtypes（公共 DTO）/ version（版本与 UA）
//	└─ internal/  transport/ws|webhook 内置通道实现（模块外不可 import）
//
// 叶子包（apierr、token、qqtypes、version）不依赖任何同模块包，其余层只允许向下引用。
package qqbot
