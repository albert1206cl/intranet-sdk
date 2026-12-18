package tests

import (
	"encoding/json"
	"errors"
	"os"
	"testing"

	intranet "github.com/hujia-team/intranet-sdk"
	"github.com/hujia-team/intranet-sdk/models"
	"github.com/hujia-team/intranet-sdk/utils"
)

// TestImageLabelHistoryFlow 通过真实网关验证 ListImageLabelHistory 的只读
// 契约：在发现仓库的镜像页里找一条已打标记录，查它的历史并核对字段；
// 顺带验证不存在的 image_id 返回 404 sentinel。环境里没有已打标镜像时跳过，
// 不会写任何数据。
func TestImageLabelHistoryFlow(t *testing.T) {
	client, err := NewTestClient()
	if err != nil {
		t.Fatalf("创建客户端失败: %v", err)
	}
	items := discoverImages(t)

	var labeled *models.ImageInfo
	for i := range items {
		if items[i].Label != nil {
			labeled = &items[i]
			break
		}
	}
	if labeled == nil {
		t.Skipf("仓库 %s 本页没有已打标镜像, 无法验证历史查询(需要先给某个镜像打标)", imageDiscoveryRepo)
	}
	t.Logf("选用已打标镜像 id=%d digest=%s labels=%v", labeled.ID, labeled.Digest, labeled.Label.Labels)

	history, err := client.Image.ListImageLabelHistory(&models.ImageLabelHistoryReq{ImageID: labeled.ID})
	if err != nil {
		t.Fatalf("ListImageLabelHistory 失败: %v", err)
	}
	if history.Total < 1 || len(history.Items) < 1 {
		t.Fatalf("已打标镜像期望至少一条历史, got total=%d", history.Total)
	}
	for _, item := range history.Items {
		switch item.Action {
		case models.ImageLabelActionCreated, models.ImageLabelActionUpdated, models.ImageLabelActionCommented:
		default:
			t.Fatalf("未知的历史 action: %s", item.Action)
		}
		if item.TagSchemaVersion == "" || item.Operator == "" || item.OperatedAt == "" {
			t.Fatalf("历史条目字段缺失: %#v", item)
		}
		if item.OperatorType != models.ImageLabelOperatorUser && item.OperatorType != models.ImageLabelOperatorServiceAccount {
			t.Fatalf("未知的 operator_type: %s", item.OperatorType)
		}
		if item.Action == models.ImageLabelActionCreated && item.PreviousLabels != nil {
			t.Fatalf("首次打标条目的 previous_labels 应为 null: %#v", item)
		}
	}
	first := history.Items[0]
	t.Logf("最新一条历史: action=%s operator=%s(%s) labels=%v", first.Action, first.Operator, first.OperatorType, first.Labels)

	t.Log("=== 测试不存在的 image_id 返回 404 sentinel ===")
	_, err = client.Image.ListImageLabelHistory(&models.ImageLabelHistoryReq{ImageID: 999999999})
	var sdkErr *utils.SDKError
	if !errors.Is(err, intranet.ErrImageLabelImageNotFound) {
		t.Fatalf("期望 ErrImageLabelImageNotFound sentinel, got %v", err)
	}
	if !errors.As(err, &sdkErr) || sdkErr.Code != utils.ErrCodeNotFound || sdkErr.ServerCode != 4 {
		t.Fatalf("期望 SDKError{Code:NotFound, ServerCode:4}, got %v", err)
	}
	t.Logf("sentinel 命中 ErrImageLabelImageNotFound, ServerCode=%d", sdkErr.ServerCode)
}

// TestImageLabelWriteFlow 会向真实镜像写入标签，只有在显式配置环境变量后
// 才执行（打标不可撤销，未打标状态无法恢复）：
//
//	INTRANET_LABEL_TEST_FULLNAME   必填，完整镜像引用（带校验码或 tag）
//	INTRANET_LABEL_TEST_LABELS_JSON 必填，如 {"gate.L2":"PASS"}
//	INTRANET_LABEL_TEST_COMMENT    可选，改标时必填
//	INTRANET_LABEL_TEST_EXPECT_DIGEST 可选，打标后核对 digest 前缀
func TestImageLabelWriteFlow(t *testing.T) {
	fullname := os.Getenv("INTRANET_LABEL_TEST_FULLNAME")
	labelsJSON := os.Getenv("INTRANET_LABEL_TEST_LABELS_JSON")
	if fullname == "" || labelsJSON == "" {
		t.Skip("未设置 INTRANET_LABEL_TEST_FULLNAME / INTRANET_LABEL_TEST_LABELS_JSON, 跳过打标写入测试")
	}
	var labels map[string]string
	if err := json.Unmarshal([]byte(labelsJSON), &labels); err != nil {
		t.Fatalf("INTRANET_LABEL_TEST_LABELS_JSON 不是合法的标签对象: %v", err)
	}

	client, err := NewTestClient()
	if err != nil {
		t.Fatalf("创建客户端失败: %v", err)
	}

	resp, err := client.Image.LabelImage(&models.ImageLabelReq{
		ImgFullname:      fullname,
		TagSchemaVersion: models.TagSchemaVersionV030,
		Labels:           labels,
		Comment:          os.Getenv("INTRANET_LABEL_TEST_COMMENT"),
	})
	if err != nil {
		t.Fatalf("LabelImage 失败: %v", err)
	}
	switch resp.Action {
	case models.ImageLabelActionCreated, models.ImageLabelActionUpdated, models.ImageLabelActionCommented, models.ImageLabelActionUnchanged:
		t.Logf("action=%s image_id=%d digest=%s labels=%v", resp.Action, resp.ImageID, resp.Digest, resp.Labels)
	default:
		t.Fatalf("未知的 action: %s", resp.Action)
	}

	if expect := os.Getenv("INTRANET_LABEL_TEST_EXPECT_DIGEST"); expect != "" {
		if len(resp.Digest) < len(expect) || resp.Digest[:len(expect)] != expect {
			t.Fatalf("digest 不符: got %s, want 前缀 %s", resp.Digest, expect)
		}
		t.Logf("digest 核对通过: %s", resp.Digest)
	}
}
