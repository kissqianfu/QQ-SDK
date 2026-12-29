package apierr

// apierr_test.go 锁定错误码判定边界（对照官方错误码表）。

import (
	"net/http"
	"testing"
)

func TestIsDuplicate(t *testing.T) {
	if !(&APIError{Code: 40054005}).IsDuplicate() {
		t.Fatal("40054005 应判为重复")
	}
	if (&APIError{Code: 40054006}).IsDuplicate() {
		t.Fatal("40054006 不应判为重复")
	}
}

func TestIsExpired(t *testing.T) {
	for _, code := range []int{40034128, 304103, 40034005, 40034026, 40034024, 40034025, 40034027} {
		if !(&APIError{Code: code}).IsExpired() {
			t.Errorf("%d 应判为过期/锚点不可用", code)
		}
	}
	if (&APIError{Code: 40034006}).IsExpired() {
		t.Fatal("内容违规不应判为过期")
	}
}

func TestIsAuth(t *testing.T) {
	if !(&APIError{HTTP: http.StatusUnauthorized}).IsAuth() {
		t.Fatal("HTTP 401 应判为鉴权失败")
	}
	for _, code := range []int{11241, 11243, 11253, 11282, 304004, 304036, 40034105, 40034127} {
		if !(&APIError{Code: code}).IsAuth() {
			t.Errorf("%d 应判为鉴权/权限错误", code)
		}
	}
	if (&APIError{Code: 40034005}).IsAuth() {
		t.Fatal("被动回复过期不应判为鉴权")
	}
}

func TestIsAnchorRejected(t *testing.T) {
	// 锚点被拒（未送达）→ 可安全降级。
	for _, code := range []int{40034024, 40034025, 40034026, 40034005, 304103, 40034128} {
		if !(&APIError{Code: code}).IsAnchorRejected() {
			t.Errorf("%d 应判为锚点被拒（可降级）", code)
		}
	}
	// 40054005 是"已发送成功被去重"，绝不能降级重发。
	if (&APIError{Code: 40054005}).IsAnchorRejected() {
		t.Fatal("40054005 是已送达去重，不应判为锚点被拒")
	}
	// 频控/内容错误换锚点也没用。
	for _, code := range []int{40034100, 40034006, 40054007} {
		if (&APIError{Code: code}).IsAnchorRejected() {
			t.Errorf("%d 不应判为锚点被拒", code)
		}
	}
}

func TestRecallResults(t *testing.T) {
	if !(&APIError{Code: 40064009}).IsRecalledByOther() {
		t.Fatal("40064009 应判为被其他成员撤回")
	}
	if !(&APIError{Code: 40064010}).IsRecalledBySelf() {
		t.Fatal("40064010 应判为已被本机器人撤回")
	}
	if (&APIError{Code: 40064009}).IsRecalledBySelf() || (&APIError{Code: 40064010}).IsRecalledByOther() {
		t.Fatal("两个撤回错误码不应互相误判")
	}
}

func TestIsRateLimited(t *testing.T) {
	if !(&APIError{Code: 40034100}).IsRateLimited() {
		t.Fatal("40034100 应判为频控")
	}
	if !(&APIError{Code: 50002}).IsRateLimited() {
		t.Fatal("50002 应判为流式频控")
	}
	if !(&APIError{HTTP: http.StatusTooManyRequests}).IsRateLimited() {
		t.Fatal("HTTP 429 应判为频控")
	}
	if (&APIError{Code: 40054007}).IsRateLimited() {
		t.Fatal("消息超长不应判为频控")
	}
}

func TestThrottleError(t *testing.T) {
	err := &ThrottleError{Layer: "group"}
	if !err.Is(ErrThrottledLocal) {
		t.Fatal("ThrottleError 不匹配 ErrThrottledLocal")
	}
	if got := err.Error(); got == "" {
		t.Fatal("Error() 为空")
	}
}

func TestTokenInvalidAndServerError(t *testing.T) {
	tokErr := &APIError{Code: 40011027}
	if !tokErr.IsTokenInvalid() || !tokErr.IsAuth() {
		t.Fatal("40011027 应判为 token 失效且属于鉴权错误")
	}
	if (&APIError{Code: 40011028}).IsTokenInvalid() {
		t.Fatal("40011028 不应判为 token 失效")
	}
	for _, code := range []int{50000000, 50015001, 59999999} {
		if !(&APIError{Code: code}).IsServerError() {
			t.Errorf("%d 应判为服务端内部错误", code)
		}
	}
	for _, code := range []int{49999999, 60000000, 40034100} {
		if (&APIError{Code: code}).IsServerError() {
			t.Errorf("%d 不应判为服务端内部错误", code)
		}
	}
}

func TestRelationAndDailyLimitErrors(t *testing.T) {
	for _, code := range []int{40011028, 40054004, 40034101, 40011036} {
		if !(&APIError{Code: code}).IsRelationInvalid() {
			t.Errorf("%d 应判为关系链失效", code)
		}
	}
	if (&APIError{Code: 40054005}).IsRelationInvalid() {
		t.Fatal("40054005 不应判为关系链失效")
	}
	for _, code := range []int{40034145, 40034146} {
		if !(&APIError{Code: code}).IsDailyLimitExceeded() {
			t.Errorf("%d 应判为日上限", code)
		}
	}
	if (&APIError{Code: 40034100}).IsDailyLimitExceeded() {
		t.Fatal("40034100 不应判为日上限")
	}
}
