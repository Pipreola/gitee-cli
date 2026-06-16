package api

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// SearchRepositoriesInput 是搜索仓库的输入参数。
//
// 参考: GET /api/v5/search/repositories
type SearchRepositoriesInput struct {
	// Query 是搜索关键字（必填），对应接口的 q 参数。
	Query string
	// Owner 筛选指定空间地址（企业、组织或个人的 path）的仓库（可选）。
	Owner string
	// Language 筛选指定语言的仓库（可选）。
	Language string
	// Fork 是否搜索包含 fork 的仓库（可选，默认否）。
	Fork bool
	// Sort 是排序字段：last_push_at / stars_count / forks_count / watches_count（可选）。
	Sort string
	// Order 是排序顺序：desc（默认）/ asc（可选）。
	Order string
	// Page 是页码（从 1 开始，默认 1）。
	Page int
	// PerPage 是每页数量（1-100，默认 20）。
	PerPage int
}

// SearchRepositories 调用 GET /search/repositories 搜索仓库。
func (c *Client) SearchRepositories(ctx context.Context, input *SearchRepositoriesInput) ([]Repository, error) {
	if input == nil || strings.TrimSpace(input.Query) == "" {
		return nil, fmt.Errorf("搜索关键字（q）不能为空")
	}

	query := url.Values{}
	query.Set("q", input.Query)
	if input.Owner != "" {
		query.Set("owner", input.Owner)
	}
	if input.Language != "" {
		query.Set("language", input.Language)
	}
	if input.Fork {
		query.Set("fork", "true")
	}
	if input.Sort != "" {
		query.Set("sort", input.Sort)
	}
	if input.Order != "" {
		query.Set("order", input.Order)
	}
	if input.Page > 0 {
		query.Set("page", fmt.Sprintf("%d", input.Page))
	}
	if input.PerPage > 0 {
		query.Set("per_page", fmt.Sprintf("%d", input.PerPage))
	}

	var repos []Repository
	if err := c.do(ctx, http.MethodGet, "/search/repositories", query, &repos); err != nil {
		return nil, err
	}
	return repos, nil
}

// SearchIssuesInput 是搜索 Issue 的输入参数。
//
// 参考: GET /api/v5/search/issues
type SearchIssuesInput struct {
	// Query 是搜索关键字（必填），对应接口的 q 参数。
	Query string
	// Repo 筛选指定仓库（path，如 owner/repo）的 issues（可选）。
	Repo string
	// Language 筛选指定语言的 issues（可选）。
	Language string
	// Label 筛选指定标签的 issues（可选）。
	Label string
	// State 筛选指定状态的 issues：open / closed / rejected（可选）。
	State string
	// Author 筛选指定创建者（username/login）的 issues（可选）。
	Author string
	// Assignee 筛选指定负责人（username/login）的 issues（可选）。
	Assignee string
	// Sort 是排序字段：created_at / last_push_at / notes_count（可选，默认最佳匹配）。
	Sort string
	// Order 是排序顺序：desc（默认）/ asc（可选）。
	Order string
	// Page 是页码（从 1 开始，默认 1）。
	Page int
	// PerPage 是每页数量（1-100，默认 20）。
	PerPage int
}

// SearchIssues 调用 GET /search/issues 搜索 Issue。
func (c *Client) SearchIssues(ctx context.Context, input *SearchIssuesInput) ([]Issue, error) {
	if input == nil || strings.TrimSpace(input.Query) == "" {
		return nil, fmt.Errorf("搜索关键字（q）不能为空")
	}

	query := url.Values{}
	query.Set("q", input.Query)
	if input.Repo != "" {
		query.Set("repo", input.Repo)
	}
	if input.Language != "" {
		query.Set("language", input.Language)
	}
	if input.Label != "" {
		query.Set("label", input.Label)
	}
	if input.State != "" {
		query.Set("state", input.State)
	}
	if input.Author != "" {
		query.Set("author", input.Author)
	}
	if input.Assignee != "" {
		query.Set("assignee", input.Assignee)
	}
	if input.Sort != "" {
		query.Set("sort", input.Sort)
	}
	if input.Order != "" {
		query.Set("order", input.Order)
	}
	if input.Page > 0 {
		query.Set("page", fmt.Sprintf("%d", input.Page))
	}
	if input.PerPage > 0 {
		query.Set("per_page", fmt.Sprintf("%d", input.PerPage))
	}

	var issues []Issue
	if err := c.do(ctx, http.MethodGet, "/search/issues", query, &issues); err != nil {
		return nil, err
	}
	return issues, nil
}

// SearchUsersInput 是搜索用户的输入参数。
//
// 参考: GET /api/v5/search/users
type SearchUsersInput struct {
	// Query 是搜索关键字（必填），对应接口的 q 参数。
	Query string
	// Sort 是排序字段：joined_at（可选，默认最佳匹配）。
	Sort string
	// Order 是排序顺序：desc（默认）/ asc（可选）。
	Order string
	// Page 是页码（从 1 开始，默认 1）。
	Page int
	// PerPage 是每页数量（1-100，默认 20）。
	PerPage int
}

// SearchUsers 调用 GET /search/users 搜索用户。
func (c *Client) SearchUsers(ctx context.Context, input *SearchUsersInput) ([]User, error) {
	if input == nil || strings.TrimSpace(input.Query) == "" {
		return nil, fmt.Errorf("搜索关键字（q）不能为空")
	}

	query := url.Values{}
	query.Set("q", input.Query)
	if input.Sort != "" {
		query.Set("sort", input.Sort)
	}
	if input.Order != "" {
		query.Set("order", input.Order)
	}
	if input.Page > 0 {
		query.Set("page", fmt.Sprintf("%d", input.Page))
	}
	if input.PerPage > 0 {
		query.Set("per_page", fmt.Sprintf("%d", input.PerPage))
	}

	var users []User
	if err := c.do(ctx, http.MethodGet, "/search/users", query, &users); err != nil {
		return nil, err
	}
	return users, nil
}
