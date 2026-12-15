// Package apierr 定义 QQ 开放平台的 API 错误与判定方法，api / qqbot 共用这一份。
package apierr

import (
	"errors"
	"fmt"
	"time"
)

// 平台业务错误码（wire 值），按语义分组；只用于 Is* 判定，wire 数值不变。
// 家族内逐码语义以官方《错误码》表为准，这里不逐一断言。
const (
	// codeDuplicate 表示 msg_id + msg_seq 判定重复（已发出过）。
	codeDuplicate = 40054005
	// codeEventIDLimitExceeded 表示 event_id 被动回复次数超限。
	codeEventIDLimitExceeded = 40034027

	// 鉴权/权限类错误码（IsAuth 的 switch 集合）。
	codeAuth11241    = 11241
	codeAuth11242    = 11242
	codeAuth11243    = 11243
	codeAuth11251    = 11251
	codeAuth11252    = 11252
	codeAuth11253    = 11253
	codeAuth11254    = 11254
	codeAuth11261    = 11261
	codeAuth11262    = 11262
	codeAuth11263    = 11263
	codeAuth11264    = 11264
	codeAuth11265    = 11265
	codeAuth11273    = 11273
	codeAuth11274    = 11274
	codeAuth11275    = 11275
	codeAuth11281    = 11281
	codeAuth11282    = 11282
	codeAuth304004   = 304004
	codeAuth304036   = 304036
	codeAuth40034105 = 40034105
	codeAuth40034127 = 40034127

	// 被动回复锚点被拒组（IsAnchorRejected；不含 codeDuplicate=已成功）。
	codeAnchor40034024 = 40034024
	codeAnchor40034025 = 40034025
	codeAnchor40034026 = 40034026
	codeAnchor40034005 = 40034005
	codeAnchor304103   = 304103
	codeAnchor40034128 = 40034128

	// 频控类错误码（IsRateLimited）。
	codeRateLimited       = 40034100 // 通用消息频控
	codeStreamRateLimited = 50002    // 流式消息接口频率限制

	// 群消息撤回结果错误码（2026-11-27 官方补充）。
	codeRecallByOther = 40064009 // 已被其他成员撤回
	codeRecallBySelf  = 40064010 // 已被本机器人撤回，重复操作无效
)

// APIError 是平台返回的错误（HTTP 非 2xx 或业务错误码）。
type APIError struct {
	Code    int // 平台错误码，如 40054005；0 表示只有 HTTP 状态
	Message string
	HTTP    int
	TraceID string
}

// Error 实现 error。
func (e *APIError) Error() string {
	return fmt.Sprintf("qqbot: api error code=%d http=%d msg=%s trace=%s", e.Code, e.HTTP, e.Message, e.TraceID)
}

// IsDuplicate 表示平台按 msg_id + msg_seq 判定重复（已发出过），业务应按成功处理。
func (e *APIError) IsDuplicate() bool { return e.Code == codeDuplicate }

// IsExpired 表示被动回复窗口/次数超限，或消息/事件锚点已过期。
// 口径 = 锚点被拒全集（见 IsAnchorRejected）∪ 40034027（event_id 次数超限），不可原样重试。
func (e *APIError) IsExpired() bool {
	return e.IsAnchorRejected() || e.Code == codeEventIDLimitExceeded
}

// IsAuth 表示凭证/权限类错误（token 失效、无权限、HTTP 401），不要原样重试。
func (e *APIError) IsAuth() bool {
	if e.HTTP == 401 {
		return true
	}
	switch e.Code {
	case codeAuth11241, codeAuth11242, codeAuth11243, codeAuth11251, codeAuth11252, codeAuth11253, codeAuth11254,
		codeAuth11261, codeAuth11262, codeAuth11263, codeAuth11264, codeAuth11265,
		codeAuth11273, codeAuth11274, codeAuth11275, codeAuth11281, codeAuth11282,
		codeAuth304004, codeAuth304036, codeAuth40034105, codeAuth40034127:
		return true
	}
	return false
}

// IsAnchorRejected 表示被动回复锚点被平台明确拒绝且消息未送达，可换下一个锚点重发。
// 不含 40054005（去重=已成功）。
func (e *APIError) IsAnchorRejected() bool {
	switch e.Code {
	case codeAnchor40034024, codeAnchor40034025, codeAnchor40034026, codeAnchor40034005,
		codeAnchor304103, codeAnchor40034128:
		return true
	}
	return false
}

// IsRecalledByOther 表示群消息已被其他成员撤回（40064009）。
func (e *APIError) IsRecalledByOther() bool { return e.Code == codeRecallByOther }

// IsRecalledBySelf 表示群消息已被本机器人撤回（40064010），重复撤回无效。
func (e *APIError) IsRecalledBySelf() bool { return e.Code == codeRecallBySelf }

// IsRateLimited 表示触发频控（平台错误码或 HTTP 429）。
// 40034100 是通用消息频控；50002 是流式消息接口的频率限制。
func (e *APIError) IsRateLimited() bool {
	return e.Code == codeRateLimited || e.Code == codeStreamRateLimited || e.HTTP == 429
}

// ErrThrottledLocal 表示本地主动配额拒绝（未调用平台），须与平台 429 区分处置。
var ErrThrottledLocal = errors.New("qqbot: 本地主动配额已满")

// ThrottleError 是本地主动配额拒绝的详细错误：Layer 供宿主导出分标签指标，
// RetryAfter 是该层预计多久后腾出额度（日上限为 0，表示要等下一个日界）。
type ThrottleError struct {
	Layer      string // group / single / relation / daily
	RetryAfter time.Duration
}

// Error 实现 error。
func (e *ThrottleError) Error() string {
	if e.RetryAfter > 0 {
		return fmt.Sprintf("qqbot: 本地主动配额已满 layer=%s retry_after=%s", e.Layer, e.RetryAfter)
	}
	return fmt.Sprintf("qqbot: 本地主动配额已满 layer=%s", e.Layer)
}

// Is 让 errors.Is(err, ErrThrottledLocal) 成立。
func (e *ThrottleError) Is(target error) bool { return target == ErrThrottledLocal }
