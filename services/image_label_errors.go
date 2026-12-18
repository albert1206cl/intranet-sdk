// Package services - image label business error mapping.
//
// 打标接口与打标历史查询接口在失败时以非 2xx HTTP 状态码返回
// {code, msg, data:null} 信封（code 1-6）。打标指南要求程序按
// HTTP 状态码和 code 判定失败原因，不要对 msg 做字符串匹配（msg 是
// 给人看的说明文字），本文件将该约定映射为 sentinel error，调用方使用
// errors.Is 判定。
package services

import (
	"encoding/json"
	"errors"

	"github.com/hujia-team/intranet-sdk/client"
	"github.com/hujia-team/intranet-sdk/utils"
)

// 服务端约定 code（打标指南 1.5 节）。
const (
	imageLabelCodeInvalidRequest = 1 // HTTP 400，msg 是一条说明文字
	imageLabelCodeUnauthorized   = 2 // HTTP 401，未登录或令牌无效
	imageLabelCodeForbidden      = 3 // HTTP 403，没有打标角色
	imageLabelCodeNotFound       = 4 // HTTP 404，镜像不存在（历史查询含"没有标签"）
	imageLabelCodeDependency     = 5 // HTTP 500，依赖故障
	imageLabelCodeInternal       = 6 // HTTP 500，其他内部错误
)

var (
	// ErrImageLabelInvalidRequest：请求有问题（格式不对、内容不合规、
	// 改标没带备注、镜像引用定位不了）。具体原因看 err.Message（msg）。
	ErrImageLabelInvalidRequest = errors.New("image label: invalid request")
	// ErrImageLabelUnauthorized：未登录，或令牌无效（含令牌未按小时刷新）。
	ErrImageLabelUnauthorized = errors.New("image label: unauthorized")
	// ErrImageLabelForbidden：账号没有打标角色，需要平台管理员分配。
	ErrImageLabelForbidden = errors.New("image label: missing label role")
	// ErrImageLabelImageNotFound：按 img_fullname / image_id 找不到镜像；
	// 历史查询在镜像没有标签时同样返回 404。
	ErrImageLabelImageNotFound = errors.New("image label: image not found")
	// ErrImageLabelDependencyFailure：依赖故障，可稍后重试。
	ErrImageLabelDependencyFailure = errors.New("image label: dependency failure")
)

// mapImageLabelHTTPError 将打标相关接口的非 2xx 响应映射为携带 sentinel
// 的 SDKError。优先按响应体信封里的 code 判定；body 不是预期信封（如网关
// 返回非 JSON）时退回按 HTTP 状态码映射。code 6（内部错误）没有专用
// sentinel，落入通用 API 错误，ServerCode 仍保留原始 code。
func mapImageLabelHTTPError(rawResp *client.RawResponse, fallback error) error {
	if rawResp == nil {
		// 没有 HTTP 响应（网络失败、请求构造失败），fallback 已是
		// 带正确 ErrorCode 的 SDKError，原样返回。
		return fallback
	}
	status, serverCode, msg := 0, 0, ""
	if rawResp != nil {
		status = rawResp.StatusCode
		var envelope struct {
			Code int    `json:"code"`
			Msg  string `json:"msg"`
		}
		if len(rawResp.Body) > 0 && json.Unmarshal(rawResp.Body, &envelope) == nil {
			serverCode, msg = envelope.Code, envelope.Msg
		}
	}
	if serverCode < imageLabelCodeInvalidRequest || serverCode > imageLabelCodeInternal {
		switch {
		case status == 400:
			serverCode = imageLabelCodeInvalidRequest
		case status == 401:
			serverCode = imageLabelCodeUnauthorized
		case status == 403:
			serverCode = imageLabelCodeForbidden
		case status == 404:
			serverCode = imageLabelCodeNotFound
		case status >= 500:
			serverCode = imageLabelCodeInternal
		}
	}
	if msg == "" && fallback != nil {
		msg = fallback.Error()
	}

	var sdkCode utils.ErrorCode
	var sentinel error
	switch serverCode {
	case imageLabelCodeInvalidRequest:
		sdkCode, sentinel = utils.ErrCodeInvalidInput, ErrImageLabelInvalidRequest
	case imageLabelCodeUnauthorized:
		sdkCode, sentinel = utils.ErrCodeUnauthorized, ErrImageLabelUnauthorized
	case imageLabelCodeForbidden:
		sdkCode, sentinel = utils.ErrCodeForbidden, ErrImageLabelForbidden
	case imageLabelCodeNotFound:
		sdkCode, sentinel = utils.ErrCodeNotFound, ErrImageLabelImageNotFound
	case imageLabelCodeDependency:
		sdkCode, sentinel = utils.ErrCodeAPIError, ErrImageLabelDependencyFailure
	default:
		sdkCode = utils.ErrCodeAPIError
	}
	return &utils.SDKError{Code: sdkCode, Message: msg, Err: sentinel, ServerCode: serverCode}
}
