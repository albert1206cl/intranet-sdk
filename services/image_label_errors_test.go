package services

import (
	"errors"
	"net/http"
	"testing"

	"github.com/hujia-team/intranet-sdk/utils"
)

func TestLabelImageBusinessErrors(t *testing.T) {
	cases := []struct {
		name         string
		status       int
		body         string
		wantSentinel error
		wantCode     utils.ErrorCode
		wantServer   int
	}{
		{
			name:         "400 tags validation",
			status:       400,
			body:         `{"code":1,"msg":"tags validation failed: gate.L2 (R12): gate_value_invalid","data":null}`,
			wantSentinel: ErrImageLabelInvalidRequest,
			wantCode:     utils.ErrCodeInvalidInput,
			wantServer:   1,
		},
		{
			name:         "404 image not found",
			status:       404,
			body:         `{"code":4,"msg":"not found","data":null}`,
			wantSentinel: ErrImageLabelImageNotFound,
			wantCode:     utils.ErrCodeNotFound,
			wantServer:   4,
		},
		{
			name:         "401 unauthorized",
			status:       401,
			body:         `{"code":2,"msg":"unauthorized","data":null}`,
			wantSentinel: ErrImageLabelUnauthorized,
			wantCode:     utils.ErrCodeUnauthorized,
			wantServer:   2,
		},
		{
			name:         "403 missing role",
			status:       403,
			body:         `{"code":3,"msg":"forbidden","data":null}`,
			wantSentinel: ErrImageLabelForbidden,
			wantCode:     utils.ErrCodeForbidden,
			wantServer:   3,
		},
		{
			name:         "500 dependency failure",
			status:       500,
			body:         `{"code":5,"msg":"dependency failure","data":null}`,
			wantSentinel: ErrImageLabelDependencyFailure,
			wantCode:     utils.ErrCodeAPIError,
			wantServer:   5,
		},
		{
			name:       "500 internal error has no sentinel",
			status:     500,
			body:       `{"code":6,"msg":"internal server error","data":null}`,
			wantCode:   utils.ErrCodeAPIError,
			wantServer: 6,
		},
		{
			name:       "non-json gateway body falls back to status",
			status:     502,
			body:       `Bad Gateway`,
			wantCode:   utils.ErrCodeAPIError,
			wantServer: 6,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			service := newImageLabelTestService(t, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			})
			_, err := service.LabelImage(labelTestRequest())
			if err == nil {
				t.Fatal("expected error")
			}
			if tc.wantSentinel != nil && !errors.Is(err, tc.wantSentinel) {
				t.Fatalf("expected sentinel %v, got %#v", tc.wantSentinel, err)
			}
			if tc.wantSentinel == nil && errors.Is(err, ErrImageLabelInvalidRequest) {
				t.Fatalf("unexpected sentinel on generic error: %#v", err)
			}
			var sdkErr *utils.SDKError
			if !errors.As(err, &sdkErr) {
				t.Fatalf("expected SDKError, got %#v", err)
			}
			if sdkErr.Code != tc.wantCode {
				t.Fatalf("unexpected sdk code: got %s, want %s (err=%v)", sdkErr.Code, tc.wantCode, err)
			}
			if sdkErr.ServerCode != tc.wantServer {
				t.Fatalf("unexpected server code: got %d, want %d", sdkErr.ServerCode, tc.wantServer)
			}
		})
	}
}
