// Package services provides business logic for the MiniEye Intranet API.
package services

import (
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/hujia-team/intranet-sdk/models"
	"github.com/hujia-team/intranet-sdk/utils"
)

// imageLabelEndpoints 打标接口与打标历史查询接口的路径（打标指南 1、2 节）。
const (
	imageLabelEndpoint        = "/api/v1/image/labels"
	imageLabelHistoryEndpoint = "/api/v1/image/label-history"

	// maxImageLabelCommentRunes 备注上限（指南 1.2 节：不超过 500 字）。
	maxImageLabelCommentRunes = 500
)

// LabelImage 给镜像写入测试结论，首次打标、改标、补充备注共用本接口。
//
// 调用账号需要打标角色（没有角色返回 403，errors.Is 判定
// ErrImageLabelForbidden）。ImgFullname 必须写完整名称并带校验码或 tag，
// 不支持片段匹配；改标（结论会变化）时 Comment 必填。操作人取自登录身份，
// 不能在请求里指定。同内容重复提交返回 action=unchanged，安全重试不会
// 重复记历史。
//
// 打标后应核对返回的 Digest 是否为预期镜像；返回的 ImageID 用于查询
// 打标历史。
func (s *imageService) LabelImage(req *models.ImageLabelReq) (*models.ImageLabelResp, error) {
	if req == nil {
		return nil, utils.NewInvalidInputError("request is required", nil)
	}
	if strings.TrimSpace(req.ImgFullname) == "" {
		return nil, utils.NewInvalidInputError("img_fullname is required", nil)
	}
	if strings.TrimSpace(req.TagSchemaVersion) == "" {
		return nil, utils.NewInvalidInputError("tag_schema_version is required", nil)
	}
	if len(req.Labels) == 0 {
		return nil, utils.NewInvalidInputError("labels must contain at least one key", nil)
	}
	if utf8.RuneCountInString(req.Comment) > maxImageLabelCommentRunes {
		return nil, utils.NewInvalidInputError("comment must not exceed 500 characters", nil)
	}

	utils.Debug("Labeling OCI image %s", req.ImgFullname)
	rawResp, err := s.httpClient.PostRaw(imageLabelEndpoint, req, nil)
	if err != nil {
		utils.Error("Failed to label OCI image: %v", err)
		return nil, mapImageLabelHTTPError(rawResp, err)
	}
	return decodeImageLabelResponse(rawResp.Body)
}

// ListImageLabelHistory 按 image_id 查询打标历史，条目按操作时间倒序。
//
// 登录即可调用，无需打标角色。image_id 取自打标响应或镜像列表；
// 镜像不存在或没有标签时返回 ErrImageLabelImageNotFound。
func (s *imageService) ListImageLabelHistory(req *models.ImageLabelHistoryReq) (*models.ImageLabelHistoryResp, error) {
	if req == nil || req.ImageID == 0 {
		return nil, utils.NewInvalidInputError("image_id is required", nil)
	}
	if err := validatePositiveOptionalUint("page_num", req.PageNum); err != nil {
		return nil, err
	}
	if err := validatePositiveOptionalUint("page_size", req.PageSize); err != nil {
		return nil, err
	}

	utils.Debug("Listing label history of image %d", req.ImageID)
	rawResp, err := s.httpClient.GetRawWithQuery(imageLabelHistoryEndpoint, imageLabelHistoryQuery(req))
	if err != nil {
		utils.Error("Failed to list image label history: %v", err)
		return nil, mapImageLabelHTTPError(rawResp, err)
	}
	return decodeImageLabelHistoryResponse(rawResp.Body)
}

func imageLabelHistoryQuery(req *models.ImageLabelHistoryReq) url.Values {
	query := url.Values{}
	query.Set("image_id", strconv.FormatUint(req.ImageID, 10))
	if req.PageNum != nil {
		query.Set("page_num", strconv.FormatUint(*req.PageNum, 10))
	}
	if req.PageSize != nil {
		query.Set("page_size", strconv.FormatUint(*req.PageSize, 10))
	}
	return query
}

// decodeImageLabelResponse 解析打标接口的 2xx 响应信封。
func decodeImageLabelResponse(body []byte) (*models.ImageLabelResp, error) {
	var envelope struct {
		Code int                    `json:"code"`
		Msg  string                 `json:"msg"`
		Data *models.ImageLabelResp `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, utils.NewInternalError("failed to decode label response", err)
	}
	if envelope.Code != 0 || envelope.Data == nil {
		return nil, utils.NewAPIError("unexpected label response: "+envelope.Msg, nil)
	}
	return envelope.Data, nil
}

// decodeImageLabelHistoryResponse 解析历史查询接口的 2xx 响应信封。
func decodeImageLabelHistoryResponse(body []byte) (*models.ImageLabelHistoryResp, error) {
	var envelope struct {
		Code int                           `json:"code"`
		Msg  string                        `json:"msg"`
		Data *models.ImageLabelHistoryResp `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, utils.NewInternalError("failed to decode label history response", err)
	}
	if envelope.Code != 0 || envelope.Data == nil {
		return nil, utils.NewAPIError("unexpected label history response: "+envelope.Msg, nil)
	}
	if envelope.Data.Items == nil {
		envelope.Data.Items = []models.ImageLabelHistoryItem{}
	}
	return envelope.Data, nil
}
