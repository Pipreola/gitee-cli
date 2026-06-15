// release.go 封装 Gitee v5 的发行版（Release）相关 API。
//
// 参考: https://gitee.com/api/v5/swagger#/getV5ReposOwnerRepoReleases
package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// ReleaseAsset 表示发行版关联的附件（download asset）。
// Gitee v5 暂未公开通用的附件上传接口；调用方在创建 Release 后通过仓库
// 页面手动上传，或使用专用的附件上传接口（按需扩展）。
type ReleaseAsset struct {
	// Name 是附件文件名。
	Name string `json:"name"`
	// BrowserDownloadURL 是浏览器可直接下载的链接。
	BrowserDownloadURL string `json:"browser_download_url"`
}

// Release 表示 Gitee 发行版（Release）的完整信息。
//
// 参考: GET /api/v5/repos/{owner}/{repo}/releases
type Release struct {
	// ID 是发行版唯一标识。
	ID int64 `json:"id"`
	// TagName 是关联的 Git tag 名称。
	TagName string `json:"tag_name"`
	// TargetCommitish 是 tag 关联的分支或 commit SHA。
	TargetCommitish string `json:"target_commitish"`
	// Prerelease 标识是否为预发布版本。
	Prerelease bool `json:"prerelease"`
	// Name 是发行版标题。
	Name string `json:"name"`
	// Body 是发行版描述（Markdown 文本）。
	Body string `json:"body"`
	// Author 是发行版作者。
	Author User `json:"author"`
	// Assets 是发行版附件列表。
	Assets []ReleaseAsset `json:"assets"`
	// CreatedAt 是发行版创建时间，RFC3339 格式。
	CreatedAt string `json:"created_at"`
}

// ListReleasesInput 是查询发行版列表的输入参数。
// 所有字段均为可选；空值由客户端跳过，让服务端使用默认值。
//
// 参考: GET /api/v5/repos/{owner}/{repo}/releases
type ListReleasesInput struct {
	// Page 是页码（从 1 开始，默认 1）。
	Page int
	// PerPage 是每页数量（1-100，默认 20）。
	PerPage int
	// Direction 是排序方向：asc / desc。Gitee 默认按创建时间倒序返回。
	Direction string
}

// ListReleases 调用 GET /repos/:owner/:repo/releases 获取发行版列表。
func (c *Client) ListReleases(ctx context.Context, owner, repo string, input *ListReleasesInput) ([]Release, error) {
	if owner == "" || repo == "" {
		return nil, fmt.Errorf("owner 和 repo 不能为空")
	}

	query := url.Values{}
	if input != nil {
		if input.Page > 0 {
			query.Set("page", fmt.Sprintf("%d", input.Page))
		}
		if input.PerPage > 0 {
			query.Set("per_page", fmt.Sprintf("%d", input.PerPage))
		}
		if input.Direction != "" {
			query.Set("direction", input.Direction)
		}
	}

	path := fmt.Sprintf("/repos/%s/%s/releases", escapePathSegment(owner), escapePathSegment(repo))

	var releases []Release
	if err := c.do(ctx, http.MethodGet, path, query, &releases); err != nil {
		return nil, err
	}
	return releases, nil
}

// GetRelease 调用 GET /repos/:owner/:repo/releases/:id 获取指定 ID 的发行版详情。
func (c *Client) GetRelease(ctx context.Context, owner, repo string, id int64) (*Release, error) {
	if owner == "" || repo == "" {
		return nil, fmt.Errorf("owner 和 repo 不能为空")
	}
	if id <= 0 {
		return nil, fmt.Errorf("发行版 ID 必须大于 0")
	}

	path := fmt.Sprintf("/repos/%s/%s/releases/%d", escapePathSegment(owner), escapePathSegment(repo), id)
	var rel Release
	if err := c.do(ctx, http.MethodGet, path, nil, &rel); err != nil {
		return nil, err
	}
	return &rel, nil
}

// GetLatestRelease 调用 GET /repos/:owner/:repo/releases/latest 获取最新的发行版。
func (c *Client) GetLatestRelease(ctx context.Context, owner, repo string) (*Release, error) {
	if owner == "" || repo == "" {
		return nil, fmt.Errorf("owner 和 repo 不能为空")
	}

	path := fmt.Sprintf("/repos/%s/%s/releases/latest", escapePathSegment(owner), escapePathSegment(repo))
	var rel Release
	if err := c.do(ctx, http.MethodGet, path, nil, &rel); err != nil {
		return nil, err
	}
	return &rel, nil
}

// GetReleaseByTag 调用 GET /repos/:owner/:repo/releases/tags/:tag 通过 tag 名称获取发行版。
func (c *Client) GetReleaseByTag(ctx context.Context, owner, repo, tag string) (*Release, error) {
	if owner == "" || repo == "" {
		return nil, fmt.Errorf("owner 和 repo 不能为空")
	}
	if tag == "" {
		return nil, fmt.Errorf("tag 不能为空")
	}

	path := fmt.Sprintf("/repos/%s/%s/releases/tags/%s", escapePathSegment(owner), escapePathSegment(repo), escapePathSegment(tag))
	var rel Release
	if err := c.do(ctx, http.MethodGet, path, nil, &rel); err != nil {
		return nil, err
	}
	return &rel, nil
}

// CreateReleaseInput 是创建发行版的输入参数。
//
// 参考: POST /api/v5/repos/{owner}/{repo}/releases
type CreateReleaseInput struct {
	// TagName 是发行版关联的 tag 名称（必填），例如 "v1.0.0"。
	TagName string `json:"tag_name"`
	// Name 是发行版标题（必填）。
	Name string `json:"name"`
	// Body 是发行版描述（必填）。
	Body string `json:"body"`
	// TargetCommitish 是 tag 创建时关联的分支或 commit SHA（必填）。
	// 当 tag 已存在时该字段被服务端忽略。
	TargetCommitish string `json:"target_commitish"`
	// Prerelease 标识是否为预发布版本（可选，默认 false）。
	Prerelease bool `json:"prerelease,omitempty"`
}

// CreateRelease 调用 POST /repos/:owner/:repo/releases 创建发行版。
func (c *Client) CreateRelease(ctx context.Context, owner, repo string, input *CreateReleaseInput) (*Release, error) {
	if input == nil {
		return nil, fmt.Errorf("input 不能为空")
	}
	if owner == "" || repo == "" {
		return nil, fmt.Errorf("owner 和 repo 不能为空")
	}
	if input.TagName == "" {
		return nil, fmt.Errorf("tag_name 是必填参数")
	}
	if input.Name == "" {
		return nil, fmt.Errorf("name 是必填参数")
	}
	if input.Body == "" {
		return nil, fmt.Errorf("body 是必填参数")
	}
	if input.TargetCommitish == "" {
		return nil, fmt.Errorf("target_commitish 是必填参数")
	}

	path := fmt.Sprintf("/repos/%s/%s/releases", escapePathSegment(owner), escapePathSegment(repo))

	body, err := json.Marshal(input)
	if err != nil {
		return nil, fmt.Errorf("序列化请求体失败: %w", err)
	}

	var rel Release
	if err := c.doWithBody(ctx, http.MethodPost, path, nil, strings.NewReader(string(body)), &rel); err != nil {
		return nil, err
	}
	return &rel, nil
}

// EditReleaseInput 是更新发行版的输入参数。
//
// 所有字段均为指针类型，遵循 PATCH 部分更新语义：
//   - nil 表示该字段保持不变（不提交到请求体）；
//   - 非 nil（即使指向空字符串）表示显式更新为该值。
type EditReleaseInput struct {
	// TagName 是 tag 名称。
	TagName *string
	// Name 是发行版标题。
	Name *string
	// Body 是发行版描述。
	Body *string
	// Prerelease 是预发布标识。
	Prerelease *bool
}

// isEmpty 判断是否没有任何待更新字段。
func (in *EditReleaseInput) isEmpty() bool {
	if in == nil {
		return true
	}
	return in.TagName == nil && in.Name == nil && in.Body == nil && in.Prerelease == nil
}

// EditRelease 调用 PATCH /repos/:owner/:repo/releases/:id 更新发行版的标题/标签/描述/预发布标识。
// 仅提交非 nil 字段，符合部分更新语义。
func (c *Client) EditRelease(ctx context.Context, owner, repo string, id int64, input *EditReleaseInput) (*Release, error) {
	if owner == "" || repo == "" {
		return nil, fmt.Errorf("owner 和 repo 不能为空")
	}
	if id <= 0 {
		return nil, fmt.Errorf("发行版 ID 必须大于 0")
	}
	if input.isEmpty() {
		return nil, fmt.Errorf("至少需要指定一个待修改字段")
	}

	path := fmt.Sprintf("/repos/%s/%s/releases/%d", escapePathSegment(owner), escapePathSegment(repo), id)

	payload := map[string]interface{}{}
	if input.TagName != nil {
		payload["tag_name"] = *input.TagName
	}
	if input.Name != nil {
		payload["name"] = *input.Name
	}
	if input.Body != nil {
		payload["body"] = *input.Body
	}
	if input.Prerelease != nil {
		payload["prerelease"] = *input.Prerelease
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("序列化请求体失败: %w", err)
	}

	var rel Release
	if err := c.doWithBody(ctx, http.MethodPatch, path, nil, strings.NewReader(string(body)), &rel); err != nil {
		return nil, err
	}
	return &rel, nil
}

// DeleteRelease 调用 DELETE /repos/:owner/:repo/releases/:id 删除发行版。
// Gitee v5 仅删除发行版本身，不会移除关联的 Git tag。
func (c *Client) DeleteRelease(ctx context.Context, owner, repo string, id int64) error {
	if owner == "" || repo == "" {
		return fmt.Errorf("owner 和 repo 不能为空")
	}
	if id <= 0 {
		return fmt.Errorf("发行版 ID 必须大于 0")
	}

	path := fmt.Sprintf("/repos/%s/%s/releases/%d", escapePathSegment(owner), escapePathSegment(repo), id)
	if err := c.do(ctx, http.MethodDelete, path, nil, nil); err != nil {
		return err
	}
	return nil
}
