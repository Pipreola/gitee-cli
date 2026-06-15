// Package api: 仓库里程碑相关接口实现。
//
// 参考: https://gitee.com/api/v5/swagger#/getV5ReposOwnerRepoMilestones
package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// Milestone 表示 Gitee 仓库的里程碑。
//
// 参考: GET /api/v5/repos/{owner}/{repo}/milestones
//
// 注意：Gitee 接口请求侧使用 state=open|closed|all，但响应侧 state 字段
// 实际取值为 "active"（开放）或 "closed"（已关闭）。客户端尽量保留原值，
// 上层渲染或筛选时再做归一化。
type Milestone struct {
	// ID 是里程碑的内部唯一标识。
	ID int64 `json:"id"`
	// Number 是里程碑在仓库内的编号（用于 API 路径）。
	Number int64 `json:"number"`
	// Title 是里程碑名称。
	Title string `json:"title"`
	// Description 是里程碑描述。
	Description string `json:"description"`
	// State 是里程碑状态：open / active / closed。
	State string `json:"state"`
	// DueOn 是截止日期（YYYY-MM-DD 或 RFC3339）。
	DueOn string `json:"due_on,omitempty"`
	// OpenIssues 是关联的开放 Issue 数量。
	OpenIssues int64 `json:"open_issues"`
	// ClosedIssues 是关联的已关闭 Issue 数量。
	ClosedIssues int64 `json:"closed_issues"`
	// CreatedAt 是创建时间。
	CreatedAt string `json:"created_at"`
	// UpdatedAt 是更新时间。
	UpdatedAt string `json:"updated_at"`
	// RepositoryID 是所属仓库 ID（部分接口返回）。
	RepositoryID int64 `json:"repository_id,omitempty"`
}

// ListMilestonesInput 是查询里程碑列表的输入参数。
// 所有字段均为可选；空值由客户端跳过，让服务端使用默认值。
type ListMilestonesInput struct {
	// State 是里程碑状态过滤：open（默认）/ closed / all。
	State string
	// Sort 是排序字段，例如 due_on。
	Sort string
	// Direction 是排序方向：asc（默认）/ desc。
	Direction string
	// Page 是页码（从 1 开始，默认 1）。
	Page int
	// PerPage 是每页数量（1-100，默认 20）。
	PerPage int
}

// ListMilestones 调用 GET /repos/:owner/:repo/milestones 获取里程碑列表。
func (c *Client) ListMilestones(ctx context.Context, owner, repo string, input *ListMilestonesInput) ([]Milestone, error) {
	if owner == "" || repo == "" {
		return nil, fmt.Errorf("owner 和 repo 不能为空")
	}

	query := url.Values{}
	if input != nil {
		if input.State != "" {
			query.Set("state", input.State)
		}
		if input.Sort != "" {
			query.Set("sort", input.Sort)
		}
		if input.Direction != "" {
			query.Set("direction", input.Direction)
		}
		if input.Page > 0 {
			query.Set("page", fmt.Sprintf("%d", input.Page))
		}
		if input.PerPage > 0 {
			query.Set("per_page", fmt.Sprintf("%d", input.PerPage))
		}
	}

	path := fmt.Sprintf("/repos/%s/%s/milestones", escapePathSegment(owner), escapePathSegment(repo))
	var milestones []Milestone
	if err := c.do(ctx, http.MethodGet, path, query, &milestones); err != nil {
		return nil, err
	}
	return milestones, nil
}

// GetMilestone 调用 GET /repos/:owner/:repo/milestones/:number 获取单个里程碑。
func (c *Client) GetMilestone(ctx context.Context, owner, repo string, number int64) (*Milestone, error) {
	if owner == "" || repo == "" {
		return nil, fmt.Errorf("owner 和 repo 不能为空")
	}
	if number <= 0 {
		return nil, fmt.Errorf("里程碑编号必须大于 0")
	}

	path := fmt.Sprintf("/repos/%s/%s/milestones/%d", escapePathSegment(owner), escapePathSegment(repo), number)
	var m Milestone
	if err := c.do(ctx, http.MethodGet, path, nil, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

// CreateMilestoneInput 是创建里程碑的输入参数。
//
// Gitee v5 文档要求 title 与 due_on 同时为必填，调用方需保证两者非空。
type CreateMilestoneInput struct {
	// Title 是里程碑名称（必填）。
	Title string `json:"title"`
	// DueOn 是截止日期（必填，格式 YYYY-MM-DD）。
	DueOn string `json:"due_on"`
	// Description 是里程碑描述（可选）。
	Description string `json:"description,omitempty"`
}

// CreateMilestone 调用 POST /repos/:owner/:repo/milestones 创建里程碑。
func (c *Client) CreateMilestone(ctx context.Context, owner, repo string, input *CreateMilestoneInput) (*Milestone, error) {
	if input == nil {
		return nil, fmt.Errorf("input 不能为空")
	}
	if owner == "" || repo == "" {
		return nil, fmt.Errorf("owner 和 repo 不能为空")
	}
	if input.Title == "" {
		return nil, fmt.Errorf("title 是必填参数")
	}
	if input.DueOn == "" {
		return nil, fmt.Errorf("due_on 是必填参数（格式 YYYY-MM-DD）")
	}

	path := fmt.Sprintf("/repos/%s/%s/milestones", escapePathSegment(owner), escapePathSegment(repo))

	body, err := json.Marshal(input)
	if err != nil {
		return nil, fmt.Errorf("序列化请求体失败: %w", err)
	}

	var m Milestone
	if err := c.doWithBody(ctx, http.MethodPost, path, nil, strings.NewReader(string(body)), &m); err != nil {
		return nil, err
	}
	return &m, nil
}

// UpdateMilestoneInput 是更新里程碑的输入参数。
//
// 所有字段均为指针类型，遵循 PATCH 部分更新语义：
//   - nil 表示该字段保持不变（不提交到请求体）；
//   - 非 nil 表示显式更新为该值。
//
// 注意：Gitee 接口要求 title 与 due_on 在 PATCH body 中必填，
// 因此 caller 在仅修改 state 时需先 GET 现有里程碑回填这两个字段。
type UpdateMilestoneInput struct {
	// Title 是里程碑名称。
	Title *string
	// State 是里程碑状态：open / closed。
	State *string
	// DueOn 是截止日期（YYYY-MM-DD）。
	DueOn *string
	// Description 是里程碑描述。
	Description *string
}

// UpdateMilestone 调用 PATCH /repos/:owner/:repo/milestones/:number 更新里程碑。
//
// 仅提交非 nil 字段，符合部分更新语义。caller 负责保证 title 与 due_on
// 的最终请求体非空（可通过先 GET 现有里程碑回填）。
func (c *Client) UpdateMilestone(ctx context.Context, owner, repo string, number int64, input *UpdateMilestoneInput) (*Milestone, error) {
	if owner == "" || repo == "" {
		return nil, fmt.Errorf("owner 和 repo 不能为空")
	}
	if number <= 0 {
		return nil, fmt.Errorf("里程碑编号必须大于 0")
	}
	if input == nil || (input.Title == nil && input.State == nil && input.DueOn == nil && input.Description == nil) {
		return nil, fmt.Errorf("至少需要指定一个待修改字段")
	}

	path := fmt.Sprintf("/repos/%s/%s/milestones/%d", escapePathSegment(owner), escapePathSegment(repo), number)

	payload := map[string]interface{}{}
	if input.Title != nil {
		payload["title"] = *input.Title
	}
	if input.State != nil {
		payload["state"] = *input.State
	}
	if input.DueOn != nil {
		payload["due_on"] = *input.DueOn
	}
	if input.Description != nil {
		payload["description"] = *input.Description
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("序列化请求体失败: %w", err)
	}

	var m Milestone
	if err := c.doWithBody(ctx, http.MethodPatch, path, nil, strings.NewReader(string(body)), &m); err != nil {
		return nil, err
	}
	return &m, nil
}

// DeleteMilestone 调用 DELETE /repos/:owner/:repo/milestones/:number 删除里程碑。
//
// 注意：Gitee 平台对里程碑只暴露删除接口而不暴露归档接口；CLI 通常以 close 命令
// 调用 UpdateMilestone(state=closed) 实现"关闭"。本方法保留供需要彻底删除时使用。
func (c *Client) DeleteMilestone(ctx context.Context, owner, repo string, number int64) error {
	if owner == "" || repo == "" {
		return fmt.Errorf("owner 和 repo 不能为空")
	}
	if number <= 0 {
		return fmt.Errorf("里程碑编号必须大于 0")
	}

	path := fmt.Sprintf("/repos/%s/%s/milestones/%d", escapePathSegment(owner), escapePathSegment(repo), number)
	return c.do(ctx, http.MethodDelete, path, nil, nil)
}
