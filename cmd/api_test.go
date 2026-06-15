package cmd

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"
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

// TestRunAPIRejectsCrossOriginURL 验证向非 Gitee host 发送请求时拒绝执行，
// 防止 access_token 被附加到第三方域名（凭证外泄）。
func TestRunAPIRejectsCrossOriginURL(t *testing.T) {
	called := false
	env := apiEnv{
		loadConfig: func() (*config.Config, error) {
			return &config.Config{Host: config.DefaultHost, Token: "secret-token"}, nil
		},
		httpClient: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				called = true
				t.Errorf("不应发送 HTTP 请求到 %s", req.URL.String())
				return nil, nil
			}),
		},
		out: &bytes.Buffer{},
	}
	opts := apiOptions{
		path:   "https://example.com/foo",
		method: "GET",
	}
	err := runAPI(context.Background(), opts, env)
	if err == nil {
		t.Fatal("期望返回同源校验错误，实际为 nil")
	}
	if !strings.Contains(err.Error(), "拒绝向非 Gitee host") {
		t.Errorf("错误信息应说明同源拒绝，实际: %v", err)
	}
	if called {
		t.Error("跨域 URL 不应触发实际 HTTP 请求")
	}
}

// TestRunAPIAllowsSameOriginFullURL 验证用户传入完整 URL 但与配置 host 同源时允许通过，
// 并且 access_token 会被正确附加。
func TestRunAPIAllowsSameOriginFullURL(t *testing.T) {
	gotURL := ""
	env := apiEnv{
		loadConfig: func() (*config.Config, error) {
			return &config.Config{Host: config.DefaultHost, Token: "secret-token"}, nil
		},
		httpClient: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				gotURL = req.URL.String()
				return &http.Response{
					StatusCode: 200,
					Body:       io.NopCloser(strings.NewReader(`{"ok":true}`)),
					Header:     make(http.Header),
				}, nil
			}),
		},
		out: &bytes.Buffer{},
	}
	opts := apiOptions{
		path:   "https://gitee.com/api/v5/user",
		method: "GET",
	}
	if err := runAPI(context.Background(), opts, env); err != nil {
		t.Fatalf("runAPI 返回错误: %v", err)
	}
	if !strings.Contains(gotURL, "access_token=secret-token") {
		t.Errorf("同源 URL 应附加 access_token，实际 URL: %s", gotURL)
	}
	if !strings.HasPrefix(gotURL, "https://gitee.com/api/v5/user") {
		t.Errorf("URL 主体应保留，实际: %s", gotURL)
	}
}

// TestRunAPIRelativePathStillWorks 验证常规相对路径不受同源校验影响。
func TestRunAPIRelativePathStillWorks(t *testing.T) {
	gotURL := ""
	env := apiEnv{
		loadConfig: func() (*config.Config, error) {
			return &config.Config{Host: config.DefaultHost, Token: "secret-token"}, nil
		},
		httpClient: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				gotURL = req.URL.String()
				return &http.Response{
					StatusCode: 200,
					Body:       io.NopCloser(strings.NewReader(`{"ok":true}`)),
					Header:     make(http.Header),
				}, nil
			}),
		},
		out: &bytes.Buffer{},
	}
	opts := apiOptions{path: "/user", method: "GET"}
	if err := runAPI(context.Background(), opts, env); err != nil {
		t.Fatalf("runAPI 返回错误: %v", err)
	}
	if !strings.Contains(gotURL, "gitee.com") {
		t.Errorf("相对路径应解析到 gitee.com，实际: %s", gotURL)
	}
	if !strings.Contains(gotURL, "access_token=secret-token") {
		t.Errorf("同源请求应附加 access_token，实际: %s", gotURL)
	}
}

// TestIsSameOrigin 单测覆盖 isSameOrigin 的各类输入。
func TestIsSameOrigin(t *testing.T) {
	mustParse := func(raw string) *url.URL {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatalf("解析 URL 失败 %q: %v", raw, err)
		}
		return u
	}
	tests := []struct {
		name       string
		configHost string
		target     *url.URL
		want       bool
		wantErr    bool
	}{
		{"同源默认 host", "https://gitee.com/api/v5", mustParse("https://gitee.com/api/v5/user"), true, false},
		{"跨域 example.com", "https://gitee.com/api/v5", mustParse("https://example.com/foo"), false, false},
		{"scheme 不一致", "https://gitee.com/api/v5", mustParse("http://gitee.com/api/v5/user"), false, false},
		{"host 大小写不敏感", "https://Gitee.com/api/v5", mustParse("https://gitee.com/api/v5/user"), true, false},
		{"配置无协议前缀", "gitee.com/api/v5", mustParse("https://gitee.com/api/v5/user"), true, false},
		{"配置 host 为空", "", mustParse("https://gitee.com/foo"), false, true},
		{"目标缺 host", "https://gitee.com", mustParse("/relative/path"), false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := isSameOrigin(tt.configHost, tt.target)
			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr = %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("isSameOrigin(%q, %s) = %v, 期望 %v", tt.configHost, tt.target.String(), got, tt.want)
			}
		})
	}
}

// TestDefaultAPIEnvHasTimeout 验证默认 HTTP client 设置了非零超时，避免无响应 endpoint 永久挂起。
func TestDefaultAPIEnvHasTimeout(t *testing.T) {
	env := defaultAPIEnv()
	if env.httpClient == nil {
		t.Fatal("默认 httpClient 不应为 nil")
	}
	if env.httpClient.Timeout <= 0 {
		t.Errorf("默认 httpClient 应设置正向超时，实际: %v", env.httpClient.Timeout)
	}
}

// roundTripFunc 是测试用的 http.RoundTripper，便于注入假响应。
type roundTripFunc func(req *http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }
