package api

// http.go 是 HTTP 传输细节模块：单次请求、重试骨架、退避、错误体解析。

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/kissqianfu/QQ-SDK/core/apierr"
	"github.com/kissqianfu/QQ-SDK/core/qqtypes"
	"github.com/kissqianfu/QQ-SDK/core/token"
	"github.com/kissqianfu/QQ-SDK/core/version"
)

// errBodyTooLarge 表示响应体超过 maxBody。
var errBodyTooLarge = errors.New("api: 响应体超过上限")

// userAgent 是统一 UA（平台用于识别接入方），版本随 VERSION 走。
var userAgent = version.UserAgent()

const (
	// maxBody 限制响应体读取，防异常大响应打爆内存。
	maxBody = 4 << 20
	// maxAttempts 是默认 REST 重试次数（Config.Retry 可覆盖）。
	maxAttempts = 3
	// retryBase 是默认重试退避基数。
	retryBase = 100 * time.Millisecond
	// maxRetryAfter 是 Retry-After 的默认等待上限（防异常头打挂调用方）。
	maxRetryAfter = 30 * time.Second
	// maxBackoff 是指数退避的上限，防极大 MaxAttempts 下延迟无限膨胀。
	maxBackoff = 30 * time.Second
)

// waitCtx 是 ctx 感知的退避等待：ctx 取消立即返回。
func waitCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// runWithRetry 是统一的重试骨架：fn 返回 retryable=false 立即返回 err；
// 否则按 retryAfter 或指数退避（base×2^(attempt-2)）+0~20% 抖动重试，超上限返回最后一次 err，ctx 取消立即返回。
func (c *Client) runWithRetry(ctx context.Context, fn func(attempt int) (retryable bool, retryAfter time.Duration, err error)) error {
	var lastErr error
	var retryAfter time.Duration
	backoff := c.retryBase
	for attempt := 1; attempt <= c.retryAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		if attempt > 1 {
			delay := backoff
			if retryAfter > 0 {
				// 服务器明确给了等待时长就精确遵守，不加抖动。
				delay = retryAfter
			} else {
				// 自己的指数退避加 0~20% 抖动。
				delay = withJitter(backoff)
				if backoff < maxBackoff {
					backoff *= 2
					if backoff > maxBackoff {
						backoff = maxBackoff
					}
				}
			}
			if err := c.sleepCtx(ctx, delay); err != nil {
				return err
			}
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		var err error
		retryable := false
		retryable, retryAfter, err = fn(attempt)
		if err == nil {
			return nil
		}
		lastErr = err
		if !retryable {
			return err
		}
		if c.log != nil {
			c.log.Warn("qqbot api 请求失败", "attempt", attempt, "err", err)
		}
	}
	return lastErr
}

// withJitter 给退避时长加 0~20% 抖动。
func withJitter(d time.Duration) time.Duration {
	if d <= 0 {
		return d
	}
	span := int64(d / 5)
	if span <= 0 {
		return d
	}
	return d + time.Duration(rand.Int63n(span+1)) // #nosec G404 -- 仅用于退避抖动，非安全用途
}

// do 发一次带重试的请求：仅服务端内部错误（HTTP 5xx / err_code 5xxxxxxx）与传输层错误
// （幂等请求）按退避重试，429 等其它错误不重试；401 / 40011027 换新 token 后重来一轮。
func (c *Client) do(ctx context.Context, method, url, tok string, body any) ([]byte, error) {
	var payload []byte
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("api: encode body: %w", err)
		}
		payload = encoded
	}

	result, err := c.sendWithRetry(ctx, method, url, tok, payload)
	// token 失效（HTTP 401 或 err_code=40011027）说明请求未被处理：换票后独立重来，
	// 与重试上限解耦（否则调用方把 MaxAttempts 设成 1 就会静默失去「换票重取一次」）。
	if err != nil && tok != "" && shouldReauth(err) {
		if newTok, ok := c.reauth(ctx); ok {
			return c.sendWithRetry(ctx, method, url, newTok, payload)
		}
	}
	return result, err
}

// sendWithRetry 是「一轮」重试：同一 token 下按幂等性重发，不含换票。
func (c *Client) sendWithRetry(ctx context.Context, method, url, tok string, payload []byte) ([]byte, error) {
	idempotent := idempotentMethod(method)
	var result []byte
	err := c.runWithRetry(ctx, func(int) (bool, time.Duration, error) {
		raw, err := c.once(ctx, method, url, tok, payload)
		if err != nil {
			// 响应体超限时不重试。
			if errors.Is(err, errBodyTooLarge) {
				return false, 0, err
			}
			// 非幂等请求遇到传输层错误默认不重试。
			if !idempotent && !c.retryNonIdempotent && ctx.Err() == nil {
				return false, 0, err
			}
			return true, 0, err
		}
		ae := responseAPIError(raw)
		if ae == nil {
			result = raw.body
			return false, 0, nil
		}
		// 官方 2026-12-18 重试策略：仅服务端内部错误可重试；非幂等请求默认不自动重发。
		if !isRetryableAPIError(ae) || (!idempotent && !c.retryNonIdempotent) {
			return false, 0, ae
		}
		return true, raw.retryAfter, ae
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// reauth 失效 token 缓存并换新 token；返回 false 表示换不到（调用方按原错误返回）。
func (c *Client) reauth(ctx context.Context) (string, bool) {
	d, ok := c.tokens.(token.Deleter)
	if !ok {
		return "", false
	}
	if derr := d.Delete(ctx); derr != nil {
		// 缓存没删掉时 Token 会命中旧 token，重发只会再次 401，按换票失败处理。
		if c.log != nil {
			c.log.Warn("qqbot api token 失效失败", "err", derr)
		}
		return "", false
	}
	newTok, terr := c.Token(ctx)
	if terr != nil {
		if c.log != nil {
			c.log.Warn("qqbot api 401 后重取 token 失败，按 401 处理", "err", terr)
		}
		return "", false
	}
	return newTok, true
}

// shouldReauth 判定错误是否应换票重试：HTTP 401，或平台 err_code=40011027
// （AccessToken 无效/过期；官方要求任意 HTTP 状态码下都应刷新凭证后重试）。
func shouldReauth(err error) bool {
	var ae *apierr.APIError
	if !errors.As(err, &ae) {
		return false
	}
	return ae.HTTP == http.StatusUnauthorized || ae.IsTokenInvalid()
}

// responseAPIError 从一次响应判定是否为错误：HTTP 非 2xx，或 2xx 响应体带非 0 err_code
// （官方 2026-12-18 指南：依据 err_code 判错，不要依据 message）。
func responseAPIError(raw *httpResult) *apierr.APIError {
	if raw == nil {
		return nil
	}
	if raw.status >= 400 {
		return parseAPIError(raw.body, raw.status)
	}
	if len(raw.body) == 0 || !bytes.Contains(raw.body, []byte(`"err_code"`)) {
		return nil
	}
	var probe struct {
		ErrCode *int `json:"err_code"`
	}
	if err := json.Unmarshal(raw.body, &probe); err != nil || probe.ErrCode == nil || *probe.ErrCode == 0 {
		return nil
	}
	return parseAPIError(raw.body, raw.status)
}

// isRetryableAPIError 按官方 2026-12-18 重试策略判定：仅服务端内部错误
// （err_code 50000000~59999999，或 HTTP 500/502/503/504 网关错误）可自动重试；
// 429 频控与其余 4xx 均不重试，避免触发平台异常调用处罚。
func isRetryableAPIError(ae *apierr.APIError) bool {
	if ae == nil {
		return false
	}
	if ae.IsServerError() {
		return true
	}
	switch ae.HTTP {
	case http.StatusInternalServerError, http.StatusBadGateway,
		http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	return false
}

// idempotentMethod 判断 HTTP 方法是否幂等（可安全重发）。
func idempotentMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPut, http.MethodDelete, http.MethodOptions:
		return true
	}
	return false
}

// httpResult 是一次响应的状态与体。
type httpResult struct {
	status     int
	body       []byte
	retryAfter time.Duration // 响应头 Retry-After 解析值（秒）；解析不了为 0
}

// once 发一次 HTTP 请求并读取响应体。
func (c *Client) once(ctx context.Context, method, url, tok string, payload []byte) (*httpResult, error) {
	var reader io.Reader
	if payload != nil {
		reader = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, reader)
	if err != nil {
		return nil, fmt.Errorf("api: build request: %w", err)
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Content-Type", "application/json")
	if tok != "" {
		req.Header.Set("Authorization", qqtypes.AuthPrefix+tok)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("api: request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	// 多读 1 字节用于判断是否超限。
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return nil, fmt.Errorf("api: read body: %w", err)
	}
	if len(body) > maxBody {
		return nil, fmt.Errorf("%w: 超过 %d 字节", errBodyTooLarge, maxBody)
	}
	return &httpResult{status: resp.StatusCode, body: body, retryAfter: parseRetryAfterLimit(resp.Header.Get("Retry-After"), c.maxRetryAfter)}, nil
}

// parseRetryAfterLimit 解析 Retry-After（秒数与 HTTP-date 两种形态都支持）；非法返回 0。
func parseRetryAfterLimit(raw string, max time.Duration) time.Duration {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	var d time.Duration
	if sec, err := strconv.ParseInt(raw, 10, 64); err == nil {
		if sec <= 0 {
			return 0
		}
		// 秒数大到 Duration 乘积会溢出为负时直接取上限（防止负 delay 反而加速重试）。
		if sec > int64(math.MaxInt64)/int64(time.Second) {
			if max > 0 {
				return max
			}
			return 0
		}
		d = time.Duration(sec) * time.Second
	} else if when, err := http.ParseTime(raw); err == nil {
		d = time.Until(when)
		if d < 0 {
			return 0
		}
	} else {
		return 0
	}
	if max > 0 && d > max {
		return max
	}
	return d
}

// isRetryableStatus 判断 HTTP 状态是否值得重试：显式枚举可重试状态，
// 不盲目重试所有 5xx（501/505/508 等语义不可重试）。
func isRetryableStatus(status int) bool {
	switch status {
	case http.StatusTooManyRequests, http.StatusInternalServerError,
		http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	return false
}

// pathURL 把相对路径补成完整地址：全包唯一拼 baseURL 的地方。
func (c *Client) pathURL(path string) string {
	return c.baseURL + path
}

// doPath 收敛「Token → do」半段，path 相对 baseURL；不额外包错误，由调用方决定前缀。
func (c *Client) doPath(ctx context.Context, method, path string, body any) ([]byte, error) {
	tok, err := c.Token(ctx)
	if err != nil {
		return nil, err
	}
	if tok == "" {
		// TokenStore 返回空串时不发无鉴权请求。
		return nil, errors.New("api: 空 access_token")
	}
	return c.do(ctx, method, c.pathURL(path), tok, body)
}

// doJSON 在 doPath 外补一层错误前缀 op。
func (c *Client) doJSON(ctx context.Context, method, path string, body any, op string) ([]byte, error) {
	raw, err := c.doPath(ctx, method, path, body)
	if err != nil {
		return nil, fmt.Errorf("api: %s: %w", op, err)
	}
	return raw, nil
}

// requestJSON = doJSON + decodeJSON：标准「发请求 → 解码响应」；out 为 nil 表示只发不收。
func (c *Client) requestJSON(ctx context.Context, method, path string, body any, op string, out any) error {
	raw, err := c.doJSON(ctx, method, path, body, op)
	if err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	if err := decodeJSON(raw, out); err != nil {
		return err
	}
	return nil
}

// getJSON 是 GET 请求 + JSON 解码的公共骨架：query 可为 nil（委托 requestJSON）。
// path 保持相对 baseURL，拼地址统一由请求层做，这里只挂 query。
func (c *Client) getJSON(ctx context.Context, path string, query url.Values, out any) error {
	full := path
	if len(query) > 0 {
		full = path + "?" + query.Encode()
	}
	return c.requestJSON(ctx, http.MethodGet, full, nil, "GET "+path, out)
}

// decodeJSON 把响应体解码到 out；空体直接视为成功。
func decodeJSON(raw []byte, out any) error {
	if len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("api: decode response: %w", err)
	}
	return nil
}

// parseAPIError 把平台错误体解析成 APIError：err_code 优先（官方口径），code 兜底。
func parseAPIError(body []byte, status int) *apierr.APIError {
	var payload struct {
		ErrCode int    `json:"err_code"`
		Code    int    `json:"code"`
		Message string `json:"message"`
		TraceID string `json:"trace_id"`
	}
	if err := json.Unmarshal(body, &payload); err != nil ||
		(payload.ErrCode == 0 && payload.Code == 0 && payload.Message == "") {
		return &apierr.APIError{HTTP: status, Message: errExcerpt(body)}
	}
	code := payload.ErrCode
	if code == 0 {
		code = payload.Code
	}
	return &apierr.APIError{Code: code, Message: payload.Message, HTTP: status, TraceID: payload.TraceID}
}

// errExcerptLen 是错误体摘要的最大字节数。
const errExcerptLen = 256

// errExcerpt 把非 JSON 错误体压成单行摘要：剔除控制字符（防日志注入）并截断。
func errExcerpt(body []byte) string {
	s := strings.TrimSpace(string(body))
	if s == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(min(len(s), errExcerptLen))
	for _, r := range s {
		switch {
		case r == '\n' || r == '\r' || r == '\t':
			r = ' '
		case r < 0x20 || r == 0x7f:
			continue // 其余控制字符直接丢弃
		}
		b.WriteRune(r)
		if b.Len() >= errExcerptLen {
			b.WriteString("…")
			break
		}
	}
	return strings.TrimSpace(b.String())
}
