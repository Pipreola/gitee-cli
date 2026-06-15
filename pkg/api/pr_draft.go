package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// SetPullRequestDraft 调用 PATCH /repos/:owner/:repo/pulls/:number 设置 PR 的草稿状态。
// draft=false 表示将草稿 PR 转为正式 PR；draft=true 表示将正式 PR 转回草稿。
func (c *Client) SetPullRequestDraft(ctx context.Context, owner, repo string, number int64, draft bool) (*PullRequest, error) {
	if owner == "" || repo == "" {
		return nil, fmt.Errorf("owner 和 repo 不能为空")
	}
	if number <= 0 {
		return nil, fmt.Errorf("PR 编号必须大于 0")
	}

	path := fmt.Sprintf("/repos/%s/%s/pulls/%d", escapePathSegment(owner), escapePathSegment(repo), number)

	body, err := json.Marshal(map[string]bool{"draft": draft})
	if err != nil {
		return nil, fmt.Errorf("序列化请求体失败: %w", err)
	}

	var pr PullRequest
	if err := c.doWithBody(ctx, http.MethodPatch, path, nil, strings.NewReader(string(body)), &pr); err != nil {
		return nil, err
	}
	return &pr, nil
}
