// Package api: 仓库标签 / 里程碑相关接口实现。
//
// 参考:
//   - https://gitee.com/api/v5/swagger#/getV5ReposOwnerRepoLabels
//   - https://gitee.com/api/v5/swagger#/getV5ReposOwnerRepoMilestones
package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// Label 表示 Gitee 仓库的标签。
//
// 参考: GET /api/v5/repos/{owner}/{repo}/labels
type Label struct {
	// ID 是标签的唯一标识。
	ID int64 `json:"id"`
	// Name 是标签名称。
	Name string `json:"name"`
	// Color 是标签颜色（十六进制，不含 # 前缀，例如 ededed）。
	Color string `json:"color"`
	// RepositoryID 是所属仓库 ID（仅在仓库标签接口中返回）。
	RepositoryID int64 `json:"repository_id,omitempty"`
	// URL 是标签的 API 地址（部分接口返回）。
	URL string `json:"url,omitempty"`
}

// ListLabels 调用 GET /repos/:owner/:repo/labels 获取仓库标签列表。
// Gitee v5 该接口不分页，一次返回全部标签。
func (c *Client) ListLabels(ctx context.Context, owner, repo string) ([]Label, error) {
	if owner == "" || repo == "" {
		return nil, fmt.Errorf("owner 和 repo 不能为空")
	}

	path := fmt.Sprintf("/repos/%s/%s/labels", escapePathSegment(owner), escapePathSegment(repo))
	var labels []Label
	if err := c.do(ctx, http.MethodGet, path, nil, &labels); err != nil {
		return nil, err
	}
	return labels, nil
}

// CreateLabelInput 是创建标签的输入参数。
type CreateLabelInput struct {
	// Name 是标签名称（必填）。
	Name string
	// Color 是标签颜色（必填，十六进制，例如 #ededed 或 ededed）。
	Color string
}

// CreateLabel 调用 POST /repos/:owner/:repo/labels 创建仓库标签。
//
// Gitee v5 接口约定按 application/x-www-form-urlencoded 提交。
func (c *Client) CreateLabel(ctx context.Context, owner, repo string, input *CreateLabelInput) (*Label, error) {
	if input == nil {
		return nil, fmt.Errorf("input 不能为空")
	}
	if owner == "" || repo == "" {
		return nil, fmt.Errorf("owner 和 repo 不能为空")
	}
	if input.Name == "" {
		return nil, fmt.Errorf("name 是必填参数")
	}
	if input.Color == "" {
		return nil, fmt.Errorf("color 是必填参数")
	}

	path := fmt.Sprintf("/repos/%s/%s/labels", escapePathSegment(owner), escapePathSegment(repo))

	form := url.Values{}
	if c.token != "" {
		form.Set("access_token", c.token)
	}
	form.Set("name", input.Name)
	form.Set("color", normalizeLabelColor(input.Color))

	var label Label
	if err := c.doForm(ctx, http.MethodPost, path, form, &label); err != nil {
		return nil, err
	}
	return &label, nil
}

// DeleteLabel 调用 DELETE /repos/:owner/:repo/labels/:name 删除指定名称的仓库标签。
func (c *Client) DeleteLabel(ctx context.Context, owner, repo, name string) error {
	if owner == "" || repo == "" {
		return fmt.Errorf("owner 和 repo 不能为空")
	}
	if name == "" {
		return fmt.Errorf("标签名称不能为空")
	}

	path := fmt.Sprintf("/repos/%s/%s/labels/%s", escapePathSegment(owner), escapePathSegment(repo), escapePathSegment(name))
	return c.do(ctx, http.MethodDelete, path, nil, nil)
}

// normalizeLabelColor 将颜色串归一化为不带 `#` 前缀的十六进制字符串。
// Gitee v5 接口接受不带 `#` 前缀的形式，但用户可能复制带 `#` 的色值。
func normalizeLabelColor(s string) string {
	s = strings.TrimSpace(s)
	return strings.TrimPrefix(s, "#")
}

// doForm 执行一次以 application/x-www-form-urlencoded 提交参数的请求，
// 适用于 Gitee 部分接口（labels 等）只接受 form 编码的场景。
//
// 与 doWithBody 不同，access_token 与业务字段一并放入 form body，URL 上不再追加查询参数。
func (c *Client) doForm(ctx context.Context, method, path string, form url.Values, out interface{}) error {
	fullURL := c.baseURL + path

	req, err := http.NewRequestWithContext(ctx, method, fullURL, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("构造请求失败: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("发送请求失败: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("读取响应失败: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return &APIError{
			StatusCode: resp.StatusCode,
			Message:    parseErrorMessage(respBody),
		}
	}

	if out != nil && len(respBody) > 0 {
		if err := json.Unmarshal(respBody, out); err != nil {
			return fmt.Errorf("解析响应失败: %w", err)
		}
	}
	return nil
}
