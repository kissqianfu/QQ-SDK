package qqtypes

import (
	"fmt"
	"net"
	"net/url"
	"strings"
)

// ValidatePresignedURL 校验平台下发的预签名地址（外部输入），供素材/富媒体两条上传链路共用。
// 口径：必须是 http/https 绝对地址；拒绝用户信息与控制字符；拒绝链路本地单播/组播、
// RFC1918/ULA 私网与未指定地址（169.254.169.254、10.x、0.0.0.0、fe80::/10 等 SSRF 跳板）；
// https 放行公网任意主机，http 仅放行回环（127.0.0.0/8、::1、localhost），
// 以便宿主指向本机 mock/代理。错误只带 field 与受限主机信息，不回显完整 raw。
func ValidatePresignedURL(field, raw string) error {
	// 先查控制字符：url.Parse 的报错会原样带上输入，先挡住避免把 query 里的 token 带进日志。
	if strings.ContainsFunc(raw, func(r rune) bool { return r < 0x20 || r == 0x7f }) {
		return fmt.Errorf("%s 含控制字符", field)
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("%s 不是合法 URL", field)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("%s scheme 必须是 http/https（当前 %q）", field, u.Scheme)
	}
	if u.Host == "" {
		return fmt.Errorf("%s 缺少主机名", field)
	}
	if u.User != nil {
		return fmt.Errorf("%s 不允许携带用户信息", field)
	}
	host := u.Hostname()
	if i := strings.LastIndexByte(host, '%'); i >= 0 {
		host = host[:i] // 去掉 IPv6 区域标识（如 fe80::1%eth0），否则 ParseIP 认不出来
	}
	if ip := net.ParseIP(host); ip != nil && (ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsPrivate()) {
		return fmt.Errorf("%s 指向链路本地/内网/未指定地址 %s，拒绝", field, ip)
	}
	if u.Scheme == "http" && !isLoopbackHost(host) {
		return fmt.Errorf("%s 的 http 仅允许回环地址", field)
	}
	// https 只允许公网主机：回环字面量（127.0.0.1/::1/localhost）没有正当用途，
	// 却是 SSRF 打本机 https 服务的跳板；http 回环保留给本地 mock。
	if u.Scheme == "https" && isLoopbackHost(host) {
		return fmt.Errorf("%s 的 https 不允许回环地址", field)
	}
	return nil
}

// isLoopbackHost 判断预签名主机是否为回环：localhost 或 net.IP.IsLoopback（含 ::1 各展开形式）。
func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
