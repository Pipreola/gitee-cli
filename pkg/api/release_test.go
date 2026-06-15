package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestListReleases_Success 验证 list 成功路径与 query 透传。
func TestListReleases_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("HTTP 方法 = %s, 期望 GET", r.Method)
		}
		if got := r.URL.Path; got != "/repos/o/r/releases" {
			t.Errorf("路径 = %q, 期望 /repos/o/r/releases", got)
		}
		q := r.URL.Query()
		if q.Get("access_token") != "tk" {
			t.Errorf("access_token 缺失")
		}
		if q.Get("page") != "2" || q.Get("per_page") != "5" || q.Get("direction") != "asc" {
			t.Errorf("query 透传不正确: %v", q)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
			{"id": 1, "tag_name": "v1.0.0", "name": "首发", "body": "x", "prerelease": false, "author": {"login": "alice"}, "assets": [], "created_at": "2024-01-01T00:00:00Z"},
			{"id": 2, "tag_name": "v1.1.0-rc1", "name": "rc", "body": "y", "prerelease": true, "author": {"login": "bob"}, "created_at": "2024-01-02T00:00:00Z"}
		]`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "tk")
	releases, err := client.ListReleases(context.Background(), "o", "r", &ListReleasesInput{Page: 2, PerPage: 5, Direction: "asc"})
	if err != nil {
		t.Fatalf("意外错误: %v", err)
	}
	if len(releases) != 2 {
		t.Fatalf("期望 2 条记录，实际 %d", len(releases))
	}
	if releases[0].TagName != "v1.0.0" || !releases[1].Prerelease {
		t.Errorf("解析结果不符合预期: %+v", releases)
	}
}

func TestListReleases_Validation(t *testing.T) {
	client := NewClient("", "tk")
	if _, err := client.ListReleases(context.Background(), "", "r", nil); err == nil {
		t.Error("期望 owner 校验错误")
	}
	if _, err := client.ListReleases(context.Background(), "o", "", nil); err == nil {
		t.Error("期望 repo 校验错误")
	}
}

func TestGetRelease_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/o/r/releases/123" {
			t.Errorf("路径 = %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id": 123, "tag_name": "v0.1", "name": "x", "body": "b", "created_at": "2024-01-01T00:00:00Z"}`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "tk")
	rel, err := client.GetRelease(context.Background(), "o", "r", 123)
	if err != nil {
		t.Fatalf("意外错误: %v", err)
	}
	if rel.ID != 123 || rel.TagName != "v0.1" {
		t.Errorf("解析结果不符合: %+v", rel)
	}
}

func TestGetRelease_Validation(t *testing.T) {
	client := NewClient("", "tk")
	if _, err := client.GetRelease(context.Background(), "", "r", 1); err == nil {
		t.Error("空 owner 应报错")
	}
	if _, err := client.GetRelease(context.Background(), "o", "r", 0); err == nil {
		t.Error("非正 ID 应报错")
	}
	if _, err := client.GetRelease(context.Background(), "o", "r", -5); err == nil {
		t.Error("负 ID 应报错")
	}
}

func TestGetLatestRelease_Path(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/o/r/releases/latest" {
			t.Errorf("路径 = %q, 期望 /repos/o/r/releases/latest", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id": 99, "tag_name": "v9.9.9", "name": "Latest"}`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "tk")
	rel, err := client.GetLatestRelease(context.Background(), "o", "r")
	if err != nil {
		t.Fatalf("意外错误: %v", err)
	}
	if rel.ID != 99 {
		t.Errorf("意外的 ID: %d", rel.ID)
	}
}

func TestGetReleaseByTag_Path(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/o/r/releases/tags/v1.0.0" {
			t.Errorf("路径 = %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id": 1, "tag_name": "v1.0.0"}`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "tk")
	rel, err := client.GetReleaseByTag(context.Background(), "o", "r", "v1.0.0")
	if err != nil {
		t.Fatalf("意外错误: %v", err)
	}
	if rel.TagName != "v1.0.0" {
		t.Errorf("意外结果: %+v", rel)
	}
}

func TestGetReleaseByTag_Validation(t *testing.T) {
	client := NewClient("", "tk")
	if _, err := client.GetReleaseByTag(context.Background(), "o", "r", ""); err == nil {
		t.Error("空 tag 应报错")
	}
}

func TestCreateRelease_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("HTTP 方法 = %s, 期望 POST", r.Method)
		}
		if r.URL.Path != "/repos/o/r/releases" {
			t.Errorf("路径 = %q", r.URL.Path)
		}
		bodyBytes, _ := io.ReadAll(r.Body)
		var got map[string]interface{}
		_ = json.Unmarshal(bodyBytes, &got)
		if got["tag_name"] != "v1.0.0" || got["name"] != "首发" || got["target_commitish"] != "master" || got["prerelease"] != true {
			t.Errorf("请求体不正确: %v", got)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id": 1, "tag_name": "v1.0.0", "name": "首发", "body": "x", "target_commitish": "master", "prerelease": true}`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "tk")
	rel, err := client.CreateRelease(context.Background(), "o", "r", &CreateReleaseInput{
		TagName: "v1.0.0", Name: "首发", Body: "x", TargetCommitish: "master", Prerelease: true,
	})
	if err != nil {
		t.Fatalf("意外错误: %v", err)
	}
	if rel.ID != 1 || !rel.Prerelease {
		t.Errorf("解析结果不符合: %+v", rel)
	}
}

func TestCreateRelease_Validation(t *testing.T) {
	client := NewClient("", "tk")
	cases := []struct {
		name  string
		owner string
		repo  string
		input *CreateReleaseInput
		want  string
	}{
		{"nil input", "o", "r", nil, "input 不能为空"},
		{"空 owner", "", "r", &CreateReleaseInput{TagName: "v", Name: "n", Body: "b", TargetCommitish: "m"}, "owner"},
		{"空 tag", "o", "r", &CreateReleaseInput{TagName: "", Name: "n", Body: "b", TargetCommitish: "m"}, "tag_name"},
		{"空 name", "o", "r", &CreateReleaseInput{TagName: "v", Name: "", Body: "b", TargetCommitish: "m"}, "name"},
		{"空 body", "o", "r", &CreateReleaseInput{TagName: "v", Name: "n", Body: "", TargetCommitish: "m"}, "body"},
		{"空 target", "o", "r", &CreateReleaseInput{TagName: "v", Name: "n", Body: "b", TargetCommitish: ""}, "target_commitish"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := client.CreateRelease(context.Background(), tc.owner, tc.repo, tc.input)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("期望错误包含 %q，实际: %v", tc.want, err)
			}
		})
	}
}

func TestEditRelease_PartialUpdate(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch {
			t.Errorf("HTTP 方法 = %s, 期望 PATCH", r.Method)
		}
		bodyBytes, _ := io.ReadAll(r.Body)
		var got map[string]interface{}
		_ = json.Unmarshal(bodyBytes, &got)
		// 仅 name 与 prerelease 被设置；tag_name / body 必须缺省
		if _, ok := got["tag_name"]; ok {
			t.Errorf("不应提交 tag_name: %v", got)
		}
		if _, ok := got["body"]; ok {
			t.Errorf("不应提交 body: %v", got)
		}
		if got["name"] != "新标题" {
			t.Errorf("name 不正确: %v", got)
		}
		if got["prerelease"] != false {
			t.Errorf("prerelease 不正确: %v", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id": 1, "name": "新标题"}`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "tk")
	name := "新标题"
	prerelease := false
	rel, err := client.EditRelease(context.Background(), "o", "r", 1, &EditReleaseInput{Name: &name, Prerelease: &prerelease})
	if err != nil {
		t.Fatalf("意外错误: %v", err)
	}
	if rel.Name != "新标题" {
		t.Errorf("意外结果: %+v", rel)
	}
}

func TestEditRelease_Validation(t *testing.T) {
	client := NewClient("", "tk")
	if _, err := client.EditRelease(context.Background(), "o", "r", 0, &EditReleaseInput{}); err == nil {
		t.Error("非正 ID 应报错")
	}
	if _, err := client.EditRelease(context.Background(), "o", "r", 1, &EditReleaseInput{}); err == nil {
		t.Error("空更新集应报错")
	}
}

func TestDeleteRelease_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("HTTP 方法 = %s, 期望 DELETE", r.Method)
		}
		if r.URL.Path != "/repos/o/r/releases/12" {
			t.Errorf("路径 = %q", r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "tk")
	if err := client.DeleteRelease(context.Background(), "o", "r", 12); err != nil {
		t.Fatalf("意外错误: %v", err)
	}
}

func TestDeleteRelease_Validation(t *testing.T) {
	client := NewClient("", "tk")
	if err := client.DeleteRelease(context.Background(), "", "r", 1); err == nil {
		t.Error("空 owner 应报错")
	}
	if err := client.DeleteRelease(context.Background(), "o", "r", 0); err == nil {
		t.Error("非正 ID 应报错")
	}
}

func TestDeleteRelease_APIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message": "release not found"}`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "tk")
	err := client.DeleteRelease(context.Background(), "o", "r", 99)
	if err == nil {
		t.Fatal("期望返回 APIError")
	}
	apiErr, ok := err.(*APIError)
	if !ok {
		t.Fatalf("期望 APIError 类型，实际 %T", err)
	}
	if apiErr.StatusCode != http.StatusNotFound {
		t.Errorf("StatusCode = %d, 期望 404", apiErr.StatusCode)
	}
}
