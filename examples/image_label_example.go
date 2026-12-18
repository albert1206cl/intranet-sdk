package main

import (
	"fmt"
	"os"
	"strings"

	intranet "github.com/hujia-team/intranet-sdk"
	"github.com/hujia-team/intranet-sdk/models"
)

// 镜像打标示例:
//
//	INTRANET_ACCESS_KEY_ID=xxx INTRANET_ACCESS_KEY_SECRET=yyy \
//	  go run examples/image_label_example.go
//
// 只带凭证运行时执行只读演示：查询镜像列表并展示各镜像的标签状态。
// 打标是写入操作且不可撤销（标签无法删除，只能改成其他结论），因此只有
// 显式指定目标镜像才会执行：
//
//	IMAGE_LABEL_EXAMPLE_FULLNAME=docker.minieye.tech/<project>/<repo>@sha256:<前缀≥8位> \
//	  go run examples/image_label_example.go
//
// 可选 INTRANET_BASE_URL 指定网关地址（默认生产环境，
// https://i-test.minieye.tech/sys-api 指向测试环境；打标功能目前只在测试环境可用）。
func main() {
	accessKeyID := os.Getenv("INTRANET_ACCESS_KEY_ID")
	accessKeySecret := os.Getenv("INTRANET_ACCESS_KEY_SECRET")
	if accessKeyID == "" || accessKeySecret == "" {
		fmt.Println("错误: 缺少STS凭证环境变量")
		fmt.Println("请设置 INTRANET_ACCESS_KEY_ID 和 INTRANET_ACCESS_KEY_SECRET 环境变量")
		os.Exit(1)
	}

	options := []intranet.Option{
		intranet.WithAccessKeyID(accessKeyID),
		intranet.WithAccessKeySecret(accessKeySecret),
		intranet.WithUserAgent("intranet-sdk-image-label-example/1.0"),
	}
	if baseURL := os.Getenv("INTRANET_BASE_URL"); baseURL != "" {
		options = append(options, intranet.WithBaseURL(baseURL))
	}

	sdk, err := intranet.NewClient(options...)
	if err != nil {
		fmt.Printf("初始化SDK失败: %v\n", err)
		os.Exit(1)
	}

	// 1. 打标（仅显式指定目标镜像时执行；需要账号有打标角色）
	fullname := os.Getenv("IMAGE_LABEL_EXAMPLE_FULLNAME")
	if fullname == "" {
		fmt.Println("未设置 IMAGE_LABEL_EXAMPLE_FULLNAME，跳过打标（只读演示）")
	} else {
		resp, err := sdk.Image.LabelImage(&models.ImageLabelReq{
			ImgFullname:      fullname,
			TagSchemaVersion: models.TagSchemaVersionV030,
			Labels:           map[string]string{"gate.L2": "PASS"},
			Comment:          "示例打标：HIL 回归通过",
		})
		if err != nil {
			fmt.Printf("打标失败: %v\n", err)
			os.Exit(1)
		}
		// 指南要求：打标后核对 digest 是不是想要的镜像
		fmt.Printf("打标成功: action=%s image_id=%d digest=%s labels=%v\n",
			resp.Action, resp.ImageID, resp.Digest, resp.Labels)
		if idx := strings.Index(fullname, "@sha256:"); idx >= 0 {
			refDigest := fullname[idx+len("@sha256:"):]
			if len(refDigest) >= 8 && !strings.HasPrefix(resp.Digest, "sha256:"+refDigest[:8]) {
				fmt.Println("警告: 请求里的校验码与响应 digest 不一致，可能打到了别的镜像，请按指南 7.5 节处理")
			}
		}

		// 2. 用返回的 image_id 查打标历史
		history, err := sdk.Image.ListImageLabelHistory(&models.ImageLabelHistoryReq{ImageID: resp.ImageID})
		if err != nil {
			fmt.Printf("查询打标历史失败: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("该镜像共 %d 条历史记录:\n", history.Total)
		for _, item := range history.Items {
			comment := "<无>"
			if item.Comment != nil {
				comment = *item.Comment
			}
			fmt.Printf("  [%s] %s(%s) %v -> %v 备注: %s\n",
				item.OperatedAt, item.Operator, item.OperatorType, item.PreviousLabels, item.Labels, comment)
		}
	}

	// 3. 镜像列表的标签状态（未打标的 Label 为 nil，不等于"不通过"）
	pageSize := uint64(10)
	resp, err := sdk.Image.ListImages(&models.ImageListReq{PageSize: &pageSize})
	if err != nil {
		fmt.Printf("查询镜像列表失败: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("\n最近 %d 条镜像的标签状态:\n", len(resp.Items))
	for _, item := range resp.Items {
		if item.Label == nil {
			fmt.Printf("  id=%d %s/%s 未打标\n", item.ID, item.ImgProject, item.ImgRepo)
			continue
		}
		fmt.Printf("  id=%d %s/%s labels=%v 打标人=%s\n", item.ID, item.ImgProject, item.ImgRepo, item.Label.Labels, item.Label.LabeledBy)
	}
}
