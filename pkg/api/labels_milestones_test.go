package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// TestListLabelsSuccess 验证标签列表正常解析，且路径正确。
func TestListLabelsSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Path; got != "/repos/owner/repo/labels" {
			t.Errorf("请求路径 = %q, 期望 /repos/owner/repo/labels", got)
		}
		if r.Method != http.MethodGet {
			t.Errorf("方法 = %q, 期望 GET", r.Method)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"id":1,"name":"bug","color":"ee0701","repository_id":42}]`))
	}))
	defer srv.Close()

	labels, err := NewClient(srv.URL, "tok").ListLabels(context.Background(), "owner", "repo")
	if err != nil {
		t.Fatalf("ListLabels 返回错误: %v", err)
	}
	if len(labels) != 1 || labels[0].Name != "bug" || labels[0].Color != "ee0701" || labels[0].RepositoryID != 42 {
		t.Errorf("解析结果 = %+v, 不符合预期", labels)
	}
}

// TestListLabelsEmptyArgs 验证空 owner/repo 报错。
func TestListLabelsEmptyArgs(t *testing.T) {
	if _, err := NewClient("", "tok").ListLabels(context.Background(), "", "repo"); err == nil {
		t.Error("期望 owner 为空时报错")
	}
}

// TestCreateLabelSuccess 验证创建标签以 form 提交，access_token / name / color 正确传递。
func TestCreateLabelSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Path; got != "/repos/owner/repo/labels" {
			t.Errorf("请求路径 = %q", got)
		}
		if r.Method != http.MethodPost {
			t.Errorf("方法 = %q, 期望 POST", r.Method)
		}
		if ct := r.Header.Get("Content-Type"); ct != "application/x-www-form-urlencoded" {
			t.Errorf("Content-Type = %q, 期望 form", ct)
		}
		body, _ := io.ReadAll(r.Body)
		form, _ := url.ParseQuery(string(body))
		if form.Get("access_token") != "tok" {
			t.Errorf("access_token = %q, 期望 tok", form.Get("access_token"))
		}
		if form.Get("name") != "bug" {
			t.Errorf("name = %q, 期望 bug", form.Get("name"))
		}
		// 颜色应去掉 # 前缀
		if form.Get("color") != "ee0701" {
			t.Errorf("color = %q, 期望 ee0701（去掉 # 前缀）", form.Get("color"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":9,"name":"bug","color":"ee0701"}`))
	}))
	defer srv.Close()

	label, err := NewClient(srv.URL, "tok").CreateLabel(context.Background(), "owner", "repo", &CreateLabelInput{
		Name:  "bug",
		Color: "#ee0701",
	})
	if err != nil {
		t.Fatalf("CreateLabel 返回错误: %v", err)
	}
	if label.ID != 9 || label.Name != "bug" {
		t.Errorf("解析结果 = %+v, 不符合预期", label)
	}
}

// TestCreateLabelValidation 验证必填字段校验。
func TestCreateLabelValidation(t *testing.T) {
	c := NewClient("", "tok")
	if _, err := c.CreateLabel(context.Background(), "owner", "repo", nil); err == nil {
		t.Error("期望 input 为 nil 时报错")
	}
	if _, err := c.CreateLabel(context.Background(), "owner", "repo", &CreateLabelInput{Color: "fff"}); err == nil {
		t.Error("期望 name 为空时报错")
	}
	if _, err := c.CreateLabel(context.Background(), "owner", "repo", &CreateLabelInput{Name: "x"}); err == nil {
		t.Error("期望 color 为空时报错")
	}
}

// TestDeleteLabelSuccess 验证删除标签的路径与方法正确。
func TestDeleteLabelSuccess(t *testing.T) {
	var hit bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hit = true
		if got := r.URL.Path; got != "/repos/owner/repo/labels/bug" {
			t.Errorf("请求路径 = %q, 期望 /repos/owner/repo/labels/bug", got)
		}
		if r.Method != http.MethodDelete {
			t.Errorf("方法 = %q, 期望 DELETE", r.Method)
		}
		if got := r.URL.Query().Get("access_token"); got != "tok" {
			t.Errorf("access_token = %q", got)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	if err := NewClient(srv.URL, "tok").DeleteLabel(context.Background(), "owner", "repo", "bug"); err != nil {
		t.Fatalf("DeleteLabel 返回错误: %v", err)
	}
	if !hit {
		t.Error("未命中服务端 handler")
	}
}

// TestDeleteLabelEscapesName 验证标签名中的特殊字符被正确转义。
func TestDeleteLabelEscapesName(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// path 经解码后应还原为含斜杠的原名
		if got := r.URL.Path; got != "/repos/owner/repo/labels/area/api" {
			t.Errorf("解码后路径 = %q", got)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	if err := NewClient(srv.URL, "tok").DeleteLabel(context.Background(), "owner", "repo", "area/api"); err != nil {
		t.Fatalf("DeleteLabel 返回错误: %v", err)
	}
}

// TestDeleteLabelEmptyName 验证空名称报错。
func TestDeleteLabelEmptyName(t *testing.T) {
	if err := NewClient("", "tok").DeleteLabel(context.Background(), "owner", "repo", ""); err == nil {
		t.Error("期望空名称报错")
	}
}

// TestNormalizeLabelColor 验证颜色归一化逻辑。
func TestNormalizeLabelColor(t *testing.T) {
	cases := map[string]string{
		"#ededed": "ededed",
		"ededed":  "ededed",
		" #fff ":  "fff",
		"":        "",
	}
	for in, want := range cases {
		if got := normalizeLabelColor(in); got != want {
			t.Errorf("normalizeLabelColor(%q) = %q, 期望 %q", in, got, want)
		}
	}
}

// TestListMilestonesSuccess 验证里程碑列表解析与查询参数传递。
func TestListMilestonesSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Path; got != "/repos/owner/repo/milestones" {
			t.Errorf("请求路径 = %q", got)
		}
		q := r.URL.Query()
		if q.Get("state") != "closed" {
			t.Errorf("state = %q, 期望 closed", q.Get("state"))
		}
		if q.Get("sort") != "due_on" {
			t.Errorf("sort = %q, 期望 due_on", q.Get("sort"))
		}
		if q.Get("direction") != "desc" {
			t.Errorf("direction = %q, 期望 desc", q.Get("direction"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"id":1,"number":3,"title":"v1.0","state":"active","open_issues":2,"closed_issues":1,"due_on":"2026-09-30"}]`))
	}))
	defer srv.Close()

	ms, err := NewClient(srv.URL, "tok").ListMilestones(context.Background(), "owner", "repo", &ListMilestonesInput{
		State:     "closed",
		Sort:      "due_on",
		Direction: "desc",
	})
	if err != nil {
		t.Fatalf("ListMilestones 返回错误: %v", err)
	}
	if len(ms) != 1 || ms[0].Number != 3 || ms[0].Title != "v1.0" || ms[0].OpenIssues != 2 {
		t.Errorf("解析结果 = %+v, 不符合预期", ms)
	}
}

// TestGetMilestoneSuccess 验证单个里程碑路径与解析。
func TestGetMilestoneSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Path; got != "/repos/owner/repo/milestones/3" {
			t.Errorf("请求路径 = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":1,"number":3,"title":"v1.0","due_on":"2026-09-30","state":"active"}`))
	}))
	defer srv.Close()

	m, err := NewClient(srv.URL, "tok").GetMilestone(context.Background(), "owner", "repo", 3)
	if err != nil {
		t.Fatalf("GetMilestone 返回错误: %v", err)
	}
	if m.Number != 3 || m.Title != "v1.0" || m.DueOn != "2026-09-30" {
		t.Errorf("解析结果 = %+v, 不符合预期", m)
	}
}

// TestGetMilestoneInvalidNumber 验证非法编号报错。
func TestGetMilestoneInvalidNumber(t *testing.T) {
	if _, err := NewClient("", "tok").GetMilestone(context.Background(), "owner", "repo", 0); err == nil {
		t.Error("期望编号为 0 时报错")
	}
}

// TestCreateMilestoneSuccess 验证创建里程碑以 JSON body 提交且字段正确。
func TestCreateMilestoneSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("方法 = %q, 期望 POST", r.Method)
		}
		if ct := r.Header.Get("Content-Type"); ct != "application/json" {
			t.Errorf("Content-Type = %q, 期望 json", ct)
		}
		body, _ := io.ReadAll(r.Body)
		var payload map[string]interface{}
		_ = json.Unmarshal(body, &payload)
		if payload["title"] != "v1.0" {
			t.Errorf("title = %v, 期望 v1.0", payload["title"])
		}
		if payload["due_on"] != "2026-09-30" {
			t.Errorf("due_on = %v, 期望 2026-09-30", payload["due_on"])
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":1,"number":3,"title":"v1.0","due_on":"2026-09-30","state":"active"}`))
	}))
	defer srv.Close()

	m, err := NewClient(srv.URL, "tok").CreateMilestone(context.Background(), "owner", "repo", &CreateMilestoneInput{
		Title: "v1.0",
		DueOn: "2026-09-30",
	})
	if err != nil {
		t.Fatalf("CreateMilestone 返回错误: %v", err)
	}
	if m.Number != 3 {
		t.Errorf("number = %d, 期望 3", m.Number)
	}
}

// TestCreateMilestoneValidation 验证必填字段校验。
func TestCreateMilestoneValidation(t *testing.T) {
	c := NewClient("", "tok")
	if _, err := c.CreateMilestone(context.Background(), "owner", "repo", nil); err == nil {
		t.Error("期望 input 为 nil 时报错")
	}
	if _, err := c.CreateMilestone(context.Background(), "owner", "repo", &CreateMilestoneInput{DueOn: "2026-01-01"}); err == nil {
		t.Error("期望 title 为空时报错")
	}
	if _, err := c.CreateMilestone(context.Background(), "owner", "repo", &CreateMilestoneInput{Title: "x"}); err == nil {
		t.Error("期望 due_on 为空时报错")
	}
}

// TestUpdateMilestoneSuccess 验证 PATCH 仅提交非 nil 字段。
func TestUpdateMilestoneSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch {
			t.Errorf("方法 = %q, 期望 PATCH", r.Method)
		}
		if got := r.URL.Path; got != "/repos/owner/repo/milestones/3" {
			t.Errorf("请求路径 = %q", got)
		}
		body, _ := io.ReadAll(r.Body)
		var payload map[string]interface{}
		_ = json.Unmarshal(body, &payload)
		if payload["state"] != "closed" {
			t.Errorf("state = %v, 期望 closed", payload["state"])
		}
		if payload["title"] != "v1.0" {
			t.Errorf("title = %v, 期望回填 v1.0", payload["title"])
		}
		// description 未提供，不应出现在 body 中
		if _, ok := payload["description"]; ok {
			t.Errorf("description 不应出现在 PATCH body 中: %v", payload)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":1,"number":3,"title":"v1.0","state":"closed"}`))
	}))
	defer srv.Close()

	state := "closed"
	title := "v1.0"
	m, err := NewClient(srv.URL, "tok").UpdateMilestone(context.Background(), "owner", "repo", 3, &UpdateMilestoneInput{
		State: &state,
		Title: &title,
	})
	if err != nil {
		t.Fatalf("UpdateMilestone 返回错误: %v", err)
	}
	if m.State != "closed" {
		t.Errorf("state = %q, 期望 closed", m.State)
	}
}

// TestUpdateMilestoneNoFields 验证无字段时报错。
func TestUpdateMilestoneNoFields(t *testing.T) {
	if _, err := NewClient("", "tok").UpdateMilestone(context.Background(), "owner", "repo", 3, &UpdateMilestoneInput{}); err == nil {
		t.Error("期望无待修改字段时报错")
	}
	if _, err := NewClient("", "tok").UpdateMilestone(context.Background(), "owner", "repo", 3, nil); err == nil {
		t.Error("期望 input 为 nil 时报错")
	}
}

// TestDeleteMilestoneSuccess 验证删除里程碑路径与方法。
func TestDeleteMilestoneSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Path; got != "/repos/owner/repo/milestones/3" {
			t.Errorf("请求路径 = %q", got)
		}
		if r.Method != http.MethodDelete {
			t.Errorf("方法 = %q, 期望 DELETE", r.Method)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	if err := NewClient(srv.URL, "tok").DeleteMilestone(context.Background(), "owner", "repo", 3); err != nil {
		t.Fatalf("DeleteMilestone 返回错误: %v", err)
	}
}

// TestMilestoneErrorPropagation 验证 API 错误向上传播为 APIError。
func TestMilestoneErrorPropagation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"Not Found"}`))
	}))
	defer srv.Close()

	_, err := NewClient(srv.URL, "tok").GetMilestone(context.Background(), "owner", "repo", 99)
	if err == nil || !strings.Contains(err.Error(), "Not Found") {
		t.Errorf("期望 Not Found 错误，实际: %v", err)
	}
}
