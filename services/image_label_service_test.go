package services

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hujia-team/intranet-sdk/client"
	"github.com/hujia-team/intranet-sdk/models"
	"github.com/hujia-team/intranet-sdk/utils"
)

func newImageLabelTestService(t *testing.T, handler http.HandlerFunc) *imageService {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	httpClient, err := client.NewHTTPClient(&client.Config{BaseURL: server.URL})
	if err != nil {
		t.Fatalf("new http client: %v", err)
	}
	return NewImageService(httpClient).(*imageService)
}

func labelTestRequest() *models.ImageLabelReq {
	return &models.ImageLabelReq{
		ImgFullname:      "docker.minieye.tech/devops/infra-guard-api@sha256:a5191334c1516aa1",
		TagSchemaVersion: models.TagSchemaVersionV030,
		Labels:           map[string]string{"gate.L2": "PASS"},
		Comment:          "HIL 回归全部通过",
	}
}

func TestLabelImage(t *testing.T) {
	service := newImageLabelTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("unexpected method: %s", r.Method)
		}
		if r.URL.Path != "/api/v1/image/labels" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if r.URL.RawQuery != "" {
			t.Fatalf("labeling must not carry query parameters: %s", r.URL.RawQuery)
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Fatalf("unexpected content-type: %s", got)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read body: %v", err)
		}
		var req models.ImageLabelReq
		if err := json.Unmarshal(body, &req); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		if req.ImgFullname != "docker.minieye.tech/devops/infra-guard-api@sha256:a5191334c1516aa1" ||
			req.TagSchemaVersion != "0.3.0" || req.Labels["gate.L2"] != "PASS" || req.Comment != "HIL 回归全部通过" {
			t.Fatalf("unexpected request body: %s", string(body))
		}

		_, _ = w.Write([]byte(`{"code":0,"msg":"success","data":{"image_id":34,"digest":"sha256:a5191334c1516aa14f3b5048b3d734c98fbfc0059ef54dfcb7f175992dcf99bb","img_tag":"mr-83-6c3d9ea3","tag_schema_version":"0.3.0","labels":{"gate.L2":"PASS"},"labeled_by":"01612","labeled_at":"2026-12-15T09:15:20UTC+8","updated_by":"01612","updated_at":"2026-12-15T09:15:20UTC+8","action":"created"}}`))
	})

	result, err := service.LabelImage(labelTestRequest())
	if err != nil {
		t.Fatalf("LabelImage error: %v", err)
	}
	if result.ImageID != 34 || result.Action != models.ImageLabelActionCreated {
		t.Fatalf("unexpected result: %#v", result)
	}
	if result.Digest != "sha256:a5191334c1516aa14f3b5048b3d734c98fbfc0059ef54dfcb7f175992dcf99bb" {
		t.Fatalf("unexpected digest: %s", result.Digest)
	}
	if result.ImgTag == nil || *result.ImgTag != "mr-83-6c3d9ea3" {
		t.Fatalf("unexpected img_tag: %#v", result.ImgTag)
	}
	if result.Labels["gate.L2"] != "PASS" || result.LabeledBy != "01612" || result.UpdatedAt == "" {
		t.Fatalf("unexpected embedded label object: %#v", result.ImageLabel)
	}
}

func TestLabelImageValidation(t *testing.T) {
	cases := []struct {
		name string
		req  *models.ImageLabelReq
	}{
		{"nil request", nil},
		{"empty fullname", &models.ImageLabelReq{TagSchemaVersion: "0.3.0", Labels: map[string]string{"gate.L2": "PASS"}}},
		{"whitespace fullname", &models.ImageLabelReq{ImgFullname: "   ", TagSchemaVersion: "0.3.0", Labels: map[string]string{"gate.L2": "PASS"}}},
		{"empty schema version", &models.ImageLabelReq{ImgFullname: "registry/a/b@sha256:a5191334", Labels: map[string]string{"gate.L2": "PASS"}}},
		{"empty labels", &models.ImageLabelReq{ImgFullname: "registry/a/b@sha256:a5191334", TagSchemaVersion: "0.3.0"}},
		{"comment too long", &models.ImageLabelReq{
			ImgFullname:      "registry/a/b@sha256:a5191334",
			TagSchemaVersion: "0.3.0",
			Labels:           map[string]string{"gate.L2": "PASS"},
			Comment:          strings.Repeat("好", 501),
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			service := newImageLabelTestService(t, func(w http.ResponseWriter, r *http.Request) {
				t.Fatal("validation must fail before any HTTP call")
			})
			_, err := service.LabelImage(tc.req)
			var sdkErr *utils.SDKError
			if !errors.As(err, &sdkErr) || sdkErr.Code != utils.ErrCodeInvalidInput {
				t.Fatalf("expected invalid input error, got %#v", err)
			}
		})
	}
}

func TestLabelImageCommentAtLimit(t *testing.T) {
	// 500 字（含）以内允许通过，由服务端处理业务规则。
	service := newImageLabelTestService(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"code":0,"msg":"success","data":{"image_id":1,"digest":"sha256:aa","tag_schema_version":"0.3.0","labels":{"gate.L2":"PASS"},"labeled_by":"u","labeled_at":"t","updated_by":"u","updated_at":"t","action":"created"}}`))
	})
	req := labelTestRequest()
	req.Comment = strings.Repeat("好", 500)
	if _, err := service.LabelImage(req); err != nil {
		t.Fatalf("comment of 500 runes should pass: %v", err)
	}
}

func TestLabelImageUnchangedIsNotError(t *testing.T) {
	service := newImageLabelTestService(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"code":0,"msg":"success","data":{"image_id":34,"digest":"sha256:aa","tag_schema_version":"0.3.0","labels":{"gate.L2":"PASS"},"labeled_by":"01612","labeled_at":"2026-12-15T09:15:20UTC+8","updated_by":"01612","updated_at":"2026-12-15T09:15:20UTC+8","action":"unchanged"}}`))
	})
	result, err := service.LabelImage(labelTestRequest())
	if err != nil {
		t.Fatalf("unchanged must not be an error: %v", err)
	}
	if result.Action != models.ImageLabelActionUnchanged {
		t.Fatalf("unexpected action: %s", result.Action)
	}
}

func TestListImageLabelHistory(t *testing.T) {
	service := newImageLabelTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Fatalf("unexpected method: %s", r.Method)
		}
		if r.URL.Path != "/api/v1/image/label-history" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		query := r.URL.Query()
		if query.Get("image_id") != "34" || query.Get("page_num") != "2" || query.Get("page_size") != "20" {
			t.Fatalf("unexpected query: %s", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"code":0,"msg":"success","data":{"total":2,"items":[
			{"action":"created","tag_schema_version":"0.3.0","previous_labels":null,"labels":{"gate.L2":"PASS"},"operator":"01612","operator_type":"user","comment":null,"operated_at":"2026-12-15T09:15:20UTC+8"},
			{"action":"updated","tag_schema_version":"0.3.0","previous_labels":{"gate.L2":"PASS"},"labels":{"gate.L2":"FAIL"},"operator":"image-labeler-test","operator_type":"service_account","comment":"回归发现 TC-128 仍然失败","operated_at":"2026-12-15T09:15:21UTC+8"}
		]}}`))
	})

	result, err := service.ListImageLabelHistory(&models.ImageLabelHistoryReq{
		ImageID:  34,
		PageNum:  uint64Ptr(2),
		PageSize: uint64Ptr(20),
	})
	if err != nil {
		t.Fatalf("ListImageLabelHistory error: %v", err)
	}
	if result.Total != 2 || len(result.Items) != 2 {
		t.Fatalf("unexpected result: %#v", result)
	}
	created := result.Items[0]
	if created.Action != models.ImageLabelActionCreated || created.PreviousLabels != nil || created.Comment != nil {
		t.Fatalf("unexpected created entry: %#v", created)
	}
	if created.OperatorType != models.ImageLabelOperatorUser {
		t.Fatalf("unexpected operator type: %s", created.OperatorType)
	}
	updated := result.Items[1]
	if updated.PreviousLabels["gate.L2"] != "PASS" || updated.Labels["gate.L2"] != "FAIL" {
		t.Fatalf("unexpected updated entry: %#v", updated)
	}
	if updated.Comment == nil || *updated.Comment == "" {
		t.Fatalf("expected comment on updated entry: %#v", updated.Comment)
	}
	if updated.OperatorType != models.ImageLabelOperatorServiceAccount {
		t.Fatalf("unexpected operator type: %s", updated.OperatorType)
	}
}

func TestListImageLabelHistoryValidation(t *testing.T) {
	cases := []struct {
		name string
		req  *models.ImageLabelHistoryReq
	}{
		{"nil request", nil},
		{"zero image_id", &models.ImageLabelHistoryReq{}},
		{"zero page_size", &models.ImageLabelHistoryReq{ImageID: 34, PageSize: uint64Ptr(0)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			service := newImageLabelTestService(t, func(w http.ResponseWriter, r *http.Request) {
				t.Fatal("validation must fail before any HTTP call")
			})
			_, err := service.ListImageLabelHistory(tc.req)
			var sdkErr *utils.SDKError
			if !errors.As(err, &sdkErr) || sdkErr.Code != utils.ErrCodeInvalidInput {
				t.Fatalf("expected invalid input error, got %#v", err)
			}
		})
	}
}

func TestListImageLabelHistoryNotFound(t *testing.T) {
	service := newImageLabelTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"code":4,"msg":"not found","data":null}`))
	})
	_, err := service.ListImageLabelHistory(&models.ImageLabelHistoryReq{ImageID: 999999999})
	if !errors.Is(err, ErrImageLabelImageNotFound) {
		t.Fatalf("expected ErrImageLabelImageNotFound, got %#v", err)
	}
}
