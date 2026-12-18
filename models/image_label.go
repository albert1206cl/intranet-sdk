// Package models defines the data structures used in the MiniEye Intranet API.
package models

// 镜像打标当前遵循的标签规范版本（指南 1.2 节：tag_schema_version）。
const TagSchemaVersionV030 = "0.3.0"

// 打标响应 data.action 的四种取值（指南 1.3 节）。unchanged 表示没有变化
// （含同内容重复提交的安全重试），调用方不应把它当成失败。
const (
	ImageLabelActionCreated   = "created"   // 首次打标
	ImageLabelActionUpdated   = "updated"   // 改标
	ImageLabelActionCommented = "commented" // 只补充备注
	ImageLabelActionUnchanged = "unchanged" // 没有变化
)

// 操作人类型（打标历史 operator_type 字段的取值）。
const (
	ImageLabelOperatorUser           = "user"            // 用户账号
	ImageLabelOperatorServiceAccount = "service_account" // 服务账号
)

// ImageLabelReq is the request body of POST /api/v1/image/labels.
//
// ImgFullname 必须写完整名称（project、repository 与库里一字不差）并带
// 校验码或 tag；打标不支持镜像查询接口的片段匹配，片段写法会被拒绝。
// Labels 至少一个键，只含本次要写的键；改标（结论会变化）时 Comment 必填。
type ImageLabelReq struct {
	ImgFullname      string            `json:"img_fullname"`
	TagSchemaVersion string            `json:"tag_schema_version"`
	Labels           map[string]string `json:"labels"`
	Comment          string            `json:"comment,omitempty"`
}

// ImageLabel describes an image's current labels. 属性名与打标响应里的标签
// 字段一致，镜像列表（ImageInfo.Label）与打标响应用同一个模型承接。
type ImageLabel struct {
	Labels           map[string]string `json:"labels"`
	TagSchemaVersion string            `json:"tag_schema_version"`
	LabeledBy        string            `json:"labeled_by"`
	LabeledAt        string            `json:"labeled_at"`
	UpdatedBy        string            `json:"updated_by"`
	UpdatedAt        string            `json:"updated_at"`
}

// ImageLabelResp is the data of a successful labeling response.
// Digest 用于打标后核对是不是想要的镜像；ImageID 用于查询打标历史。
type ImageLabelResp struct {
	ImageID uint64  `json:"image_id"`
	Digest  string  `json:"digest"`
	ImgTag  *string `json:"img_tag,omitempty"`
	Action  string  `json:"action"`
	// ImageLabel 以匿名方式嵌入，JSON 字段平铺在顶层，
	// 与服务端返回结构保持一致。
	ImageLabel
}

// ImageLabelHistoryReq is the query of GET /api/v1/image/label-history.
// 用 ImageID 定位（tag 会移动，按 tag 查可能查到另一个镜像的历史）；
// PageNum/PageSize 为 nil 时使用服务端默认分页（第 1 页、每页 10 条）。
type ImageLabelHistoryReq struct {
	ImageID  uint64
	PageNum  *uint64
	PageSize *uint64
}

// ImageLabelHistoryItem is one entry of the labeling history. 条目按操作
// 时间倒序返回。首次打标条目的 PreviousLabels 为 nil；Comment 为 nil 表示
// 该条没有备注。
type ImageLabelHistoryItem struct {
	Action           string            `json:"action"`
	TagSchemaVersion string            `json:"tag_schema_version"`
	PreviousLabels   map[string]string `json:"previous_labels"`
	Labels           map[string]string `json:"labels"`
	Operator         string            `json:"operator"`
	OperatorType     string            `json:"operator_type"`
	Comment          *string           `json:"comment"`
	OperatedAt       string            `json:"operated_at"`
}

// ImageLabelHistoryResp is the paginated labeling history of one image.
type ImageLabelHistoryResp struct {
	Total uint64                  `json:"total"`
	Items []ImageLabelHistoryItem `json:"items"`
}
