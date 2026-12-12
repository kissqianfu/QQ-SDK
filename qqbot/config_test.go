package qqbot

import (
	"strings"
	"testing"
)

func TestConfigValidate(t *testing.T) {
	valid := Config{AppID: "app", AppSecret: "secret"}
	if err := valid.Validate(); err != nil {
		t.Fatalf("Validate(valid) error = %v", err)
	}

	tests := []struct {
		name string
		cfg  Config
		want string
	}{
		{name: "no appid", cfg: Config{AppSecret: "s"}, want: "AppID"},
		{name: "no secret", cfg: Config{AppID: "a"}, want: "AppSecret"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.cfg.Validate()
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Validate() = %v, want error mentioning %q", err, tt.want)
			}
		})
	}
}

// TestConfigValidateURLSchemes BaseURL/TokenURL 只放行 http/https；http 兼容本地测试端点。
func TestConfigValidateURLSchemes(t *testing.T) {
	for _, raw := range []string{"ftp://host/x", "file:///etc/passwd", "gopher://host/x"} {
		for _, field := range []string{"BaseURL", "TokenURL"} {
			cfg := Config{AppID: "a", AppSecret: "s"}
			if field == "BaseURL" {
				cfg.BaseURL = raw
			} else {
				cfg.TokenURL = raw
			}
			err := cfg.Validate()
			if err == nil || !strings.Contains(err.Error(), field) {
				t.Fatalf("%s=%q: Validate() = %v, want error mentioning %s", field, raw, err, field)
			}
		}
	}
	cfg := Config{AppID: "a", AppSecret: "s", BaseURL: "http://127.0.0.1:8080", TokenURL: "https://api.example.com/token"}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate(http/https endpoints) error = %v", err)
	}
}
