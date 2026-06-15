// Package cmd 定义 api 命令，用于直接调用 Gitee API。
package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"gitee-cli/pkg/config"
)

// newAPICmd 创建 api 命令。
func newAPICmd() *cobra.Command {
	var (
		method      string
		inputData   string
		inputFile   string
		headers     []string
		formFields  []string
		queryParams []string
		rawOutput   bool
	)

	cmd := &cobra.Command{
		Use:   "api <path>",
		Short: "直接调用 Gitee API",
		Long: `直接调用 Gitee API，类似 gh api 命令。

path 参数是 API 路径，可以是完整 URL 或相对路径（相对于 /api/v5）。
支持自定义 HTTP 方法、请求体、查询参数和请求头。

认证令牌会自动添加到请求中（通过 access_token 查询参数）。`,
		Example: `  # 获取当前用户信息
  gitee api /user

  # 使用相对路径
  gitee api user

  # 获取仓库信息
  gitee api /repos/owner/repo

  # 创建 Issue (POST 请求)
  gitee api /repos/owner/repo/issues -X POST -f title="Bug report" -f body="Description"

  # 使用 JSON 输入
  gitee api /repos/owner/repo/issues -X POST --input '{"title":"Bug","body":"Fix it"}'

  # 添加查询参数
  gitee api /user/repos -F state=all -F sort=updated

  # 原始输出（不格式化 JSON）
  gitee api /user --raw`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts := apiOptions{
				path:        args[0],
				method:      method,
				inputData:   inputData,
				inputFile:   inputFile,
				headers:     headers,
				formFields:  formFields,
				queryParams: queryParams,
				rawOutput:   rawOutput,
			}
			return runAPI(context.Background(), opts, defaultAPIEnv())
		},
	}

	cmd.Flags().StringVarP(&method, "method", "X", "GET", "HTTP 方法 (GET, POST, PUT, PATCH, DELETE)")
	cmd.Flags().StringVar(&inputData, "input", "", "JSON 输入数据")
	cmd.Flags().StringVar(&inputFile, "input-file", "", "从文件读取输入数据")
	cmd.Flags().StringArrayVarP(&headers, "header", "H", nil, "添加请求头 (格式: 'Key: Value')")
	cmd.Flags().StringArrayVarP(&queryParams, "field", "F", nil, "添加查询参数 (格式: 'key=value')")
	cmd.Flags().BoolVar(&rawOutput, "raw", false, "输出原始响应（不格式化 JSON）")

	// 添加 -f 作为表单字段快捷方式（用于 POST/PUT/PATCH 请求体）
	cmd.Flags().StringArrayVarP(&formFields, "form-field", "f", nil, "添加表单字段到请求体 (格式: 'key=value')")

	return cmd
}

// apiOptions 收集 api 命令的参数。
type apiOptions struct {
	path        string
	method      string
	inputData   string
	inputFile   string
	headers     []string
	formFields  []string
	queryParams []string
	rawOutput   bool
}

// apiEnv 聚合 api 命令的外部依赖。
type apiEnv struct {
	loadConfig func() (*config.Config, error)
	httpClient *http.Client
	out        io.Writer
}

// defaultAPIEnv 返回基于真实依赖的环境。
func defaultAPIEnv() apiEnv {
	return apiEnv{
		loadConfig: config.Load,
		// 与 pkg/api.Client 默认超时一致，避免无响应 endpoint 无限挂起。
		httpClient: &http.Client{Timeout: 30 * time.Second},
		out:        os.Stdout,
	}
}

// runAPI 执行 api 命令的核心逻辑。
func runAPI(ctx context.Context, opts apiOptions, env apiEnv) error {
	// 加载配置
	cfg, err := env.loadConfig()
	if err != nil {
		return fmt.Errorf("加载配置失败: %w", err)
	}
	if cfg.Token == "" {
		return fmt.Errorf("未登录，请先运行 'gitee auth login' 进行认证")
	}

	// 规范化方法名
	method := strings.ToUpper(opts.method)
	validMethods := map[string]bool{
		"GET": true, "POST": true, "PUT": true, "PATCH": true, "DELETE": true,
	}
	if !validMethods[method] {
		return fmt.Errorf("不支持的 HTTP 方法: %s", opts.method)
	}

	// 构造完整 URL
	fullURL, err := buildAPIURL(cfg.Host, opts.path)
	if err != nil {
		return err
	}

	// 添加查询参数
	parsedURL, err := url.Parse(fullURL)
	if err != nil {
		return fmt.Errorf("解析 URL 失败: %w", err)
	}

	// 凭证保护：仅在目标 URL 与配置 host 同源时附加 access_token，
	// 防止用户传入外部 URL（如 https://example.com/foo）导致 Gitee 令牌泄漏到第三方域名。
	sameOrigin, err := isSameOrigin(cfg.Host, parsedURL)
	if err != nil {
		return err
	}
	if !sameOrigin {
		return fmt.Errorf("出于凭证安全考虑，拒绝向非 Gitee host 发送请求: %s（请使用相对路径或 %s 域下的完整 URL）", parsedURL.Host, cfg.Host)
	}

	query := parsedURL.Query()
	query.Set("access_token", cfg.Token)

	// 解析用户提供的查询参数
	for _, param := range opts.queryParams {
		parts := strings.SplitN(param, "=", 2)
		if len(parts) != 2 {
			return fmt.Errorf("无效的查询参数格式: %s (期望 'key=value')", param)
		}
		query.Set(parts[0], parts[1])
	}
	parsedURL.RawQuery = query.Encode()

	// 准备请求体
	var body io.Reader
	if opts.inputData != "" && opts.inputFile != "" {
		return fmt.Errorf("不能同时使用 --input 和 --input-file")
	}
	if opts.inputData != "" && len(opts.formFields) > 0 {
		return fmt.Errorf("不能同时使用 --input 和 -f/--form-field")
	}
	if opts.inputFile != "" && len(opts.formFields) > 0 {
		return fmt.Errorf("不能同时使用 --input-file 和 -f/--form-field")
	}

	if opts.inputFile != "" {
		file, err := os.Open(opts.inputFile)
		if err != nil {
			return fmt.Errorf("打开输入文件失败: %w", err)
		}
		defer file.Close()
		body = file
	} else if opts.inputData != "" {
		body = strings.NewReader(opts.inputData)
	} else if len(opts.formFields) > 0 {
		// 解析 -f 表单字段
		formData := make(map[string]string)
		for _, field := range opts.formFields {
			parts := strings.SplitN(field, "=", 2)
			if len(parts) != 2 {
				return fmt.Errorf("无效的表单字段格式: %s (期望 'key=value')", field)
			}
			formData[parts[0]] = parts[1]
		}
		if (method == "POST" || method == "PUT" || method == "PATCH") && len(formData) > 0 {
			jsonData, err := json.Marshal(formData)
			if err != nil {
				return fmt.Errorf("编码表单字段失败: %w", err)
			}
			body = strings.NewReader(string(jsonData))
		}
	}

	// 创建请求
	req, err := http.NewRequestWithContext(ctx, method, parsedURL.String(), body)
	if err != nil {
		return fmt.Errorf("创建请求失败: %w", err)
	}

	// 设置默认头
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	// 添加自定义请求头
	for _, h := range opts.headers {
		if strings.Contains(h, ":") {
			parts := strings.SplitN(h, ":", 2)
			if len(parts) == 2 {
				req.Header.Set(strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1]))
			}
		}
	}

	// 发送请求
	resp, err := env.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("发送请求失败: %w", err)
	}
	defer resp.Body.Close()

	// 读取响应体
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("读取响应失败: %w", err)
	}

	// 检查错误状态码
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var errMsg string
		var parsed struct {
			Message string `json:"message"`
			Error   string `json:"error"`
		}
		if json.Unmarshal(respBody, &parsed) == nil {
			if parsed.Message != "" {
				errMsg = parsed.Message
			} else if parsed.Error != "" {
				errMsg = parsed.Error
			}
		}
		if errMsg == "" {
			errMsg = string(respBody)
		}
		return fmt.Errorf("API 请求失败 (HTTP %d): %s", resp.StatusCode, errMsg)
	}

	// 输出响应
	if opts.rawOutput {
		fmt.Fprint(env.out, string(respBody))
	} else {
		// 格式化 JSON 输出
		var jsonData interface{}
		if err := json.Unmarshal(respBody, &jsonData); err != nil {
			// 如果不是 JSON，直接输出
			fmt.Fprint(env.out, string(respBody))
		} else {
			formatted, err := json.MarshalIndent(jsonData, "", "  ")
			if err != nil {
				fmt.Fprint(env.out, string(respBody))
			} else {
				fmt.Fprintln(env.out, string(formatted))
			}
		}
	}

	return nil
}

// buildAPIURL 构造完整的 API URL。
// 如果 path 是完整 URL，直接返回；否则拼接到 host 的 /api/v5 路径下。
func buildAPIURL(host, path string) (string, error) {
	// 如果已经是完整 URL，直接返回
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		return path, nil
	}

	// 确保 host 有协议前缀
	if !strings.HasPrefix(host, "http://") && !strings.HasPrefix(host, "https://") {
		host = "https://" + host
	}

	// 去除末尾斜杠
	host = strings.TrimRight(host, "/")

	// 如果 path 已经以 /api/v5 开头，直接拼接
	if strings.HasPrefix(path, "/api/v5") {
		return host + path, nil
	}

	// 如果 host 已经包含 /api/v5，直接拼接 path
	if strings.HasSuffix(host, "/api/v5") {
		// 去除开头的斜杠（如果有）
		path = strings.TrimLeft(path, "/")
		return host + "/" + path, nil
	}

	// 否则，添加 /api/v5 前缀
	path = strings.TrimLeft(path, "/")
	return host + "/api/v5/" + path, nil
}

// isSameOrigin 检查 target URL 是否与配置的 Gitee host 同源（同 scheme + host）。
// 用于在附加 access_token 之前做安全校验，避免凭证泄漏到第三方域名。
// host 为空或解析失败时返回 error，由调用方决定如何处理。
func isSameOrigin(configHost string, target *url.URL) (bool, error) {
	hostStr := strings.TrimSpace(configHost)
	if hostStr == "" {
		return false, fmt.Errorf("配置 host 为空，无法进行同源校验")
	}
	if !strings.HasPrefix(hostStr, "http://") && !strings.HasPrefix(hostStr, "https://") {
		hostStr = "https://" + hostStr
	}
	configURL, err := url.Parse(hostStr)
	if err != nil {
		return false, fmt.Errorf("解析配置 host 失败: %w", err)
	}
	if target.Host == "" {
		// 没有 host 一般出现在解析失败或纯路径情况，buildAPIURL 之后不应出现
		return false, fmt.Errorf("目标 URL 缺少 host: %s", target.String())
	}
	return strings.EqualFold(configURL.Scheme, target.Scheme) && strings.EqualFold(configURL.Host, target.Host), nil
}
