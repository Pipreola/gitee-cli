package cmd

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"testing"

	"gitee-cli/pkg/config"
)

// TestRunAPINoAuth 验证未登录时报错。
func TestRunAPINoAuth(t *testing.T) {
	env := apiEnv{
		loadConfig: func() (*config.Config, error) {
			return &config.Config{Token: ""}, nil
		},
		out: &bytes.Buffer{},
	}
	opts := apiOptions{path: "/user"}
	err := runAPI(context.Background(), opts, env)
	if err == nil || !strings.Contains(err.Error(), "未登录") {
		t.Errorf("期望未登录错误，实际: %v", err)
	}
}

// TestRunAPIInvalidMethod 验证不支持的 HTTP 方法。
func TestRunAPIInvalidMethod(t *testing.T) {
	env := apiEnv{
		loadConfig: func() (*config.Config, error) {
			return &config.Config{Host: "https://gitee.com/api/v5", Token: "tok"}, nil
		},
		out: &bytes.Buffer{},
	}
	opts := apiOptions{path: "/user", method: "INVALID"}
	err := runAPI(context.Background(), opts, env)
	if err == nil || !strings.Contains(err.Error(), "不支持的 HTTP 方法") {
		t.Errorf("期望不支持的方法错误，实际: %v", err)
	}
}

// TestRunAPIMutuallyExclusiveInput 验证互斥输入选项。
func TestRunAPIMutuallyExclusiveInput(t *testing.T) {
	env := apiEnv{
		loadConfig: func() (*config.Config, error) {
			return &config.Config{Host: "https://gitee.com/api/v5", Token: "tok"}, nil
		},
		httpClient: &http.Client{},
		out:        &bytes.Buffer{},
	}
	opts := apiOptions{
		path:      "/user",
		method:    "GET",
		inputData: `{"key":"value"}`,
		inputFile: "/tmp/test.json",
	}
	err := runAPI(context.Background(), opts, env)
	if err == nil || !strings.Contains(err.Error(), "不能同时使用") {
		t.Errorf("期望互斥输入错误，实际: %v", err)
	}
}

// TestRunAPIInvalidQueryParam 验证无效的查询参数格式。
func TestRunAPIInvalidQueryParam(t *testing.T) {
	env := apiEnv{
		loadConfig: func() (*config.Config, error) {
			return &config.Config{Host: "https://gitee.com/api/v5", Token: "tok"}, nil
		},
		httpClient: &http.Client{},
		out:        &bytes.Buffer{},
	}
	opts := apiOptions{
		path:        "/user",
		method:      "GET",
		queryParams: []string{"invalid_format"},
	}
	err := runAPI(context.Background(), opts, env)
	if err == nil || !strings.Contains(err.Error(), "无效的查询参数格式") {
		t.Errorf("期望无效查询参数错误，实际: %v", err)
	}
}

// TestBuildAPIURL 测试 URL 构造逻辑。
func TestBuildAPIURL(t *testing.T) {
	tests := []struct {
		name     string
		host     string
		path     string
		expected string
	}{
		{
			name:     "完整 URL",
			host:     "https://gitee.com/api/v5",
			path:     "https://example.com/api/endpoint",
			expected: "https://example.com/api/endpoint",
		},
		{
			name:     "相对路径",
			host:     "https://gitee.com/api/v5",
			path:     "user",
			expected: "https://gitee.com/api/v5/user",
		},
		{
			name:     "带前导斜杠的相对路径",
			host:     "https://gitee.com/api/v5",
			path:     "/user",
			expected: "https://gitee.com/api/v5/user",
		},
		{
			name:     "已包含 /api/v5 前缀",
			host:     "https://gitee.com",
			path:     "/api/v5/user",
			expected: "https://gitee.com/api/v5/user",
		},
		{
			name:     "Host 无协议前缀",
			host:     "gitee.com",
			path:     "user",
			expected: "https://gitee.com/api/v5/user",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := buildAPIURL(tt.host, tt.path)
			if err != nil {
				t.Fatalf("buildAPIURL 返回错误: %v", err)
			}
			if result != tt.expected {
				t.Errorf("buildAPIURL(%q, %q) = %q, 期望 %q", tt.host, tt.path, result, tt.expected)
			}
		})
	}
}
