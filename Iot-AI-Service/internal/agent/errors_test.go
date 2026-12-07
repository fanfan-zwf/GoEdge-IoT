/*
* 日期: 2026.12.07
* 作用: 验证方舟错误 → 对外错误码的映射，重点覆盖 404 模型未开通的分支。
 */
package agent

import (
	"ai/internal/repo/ark"
	"errors"
	"fmt"
	"testing"
)

func Test_MapArkError(t *testing.T) {
	cases := []struct {
		name     string
		err      error
		wantCode string
	}{
		{"model_not_open", &ark.UpstreamError{Status: 404, Code: "ModelNotOpen"}, Error_AI_Model_Not_Open},
		{"endpoint_not_found", &ark.UpstreamError{Status: 404, Code: "InvalidEndpointOrModel.NotFound"}, Error_AI_Model_Not_Open},
		{"other_404", &ark.UpstreamError{Status: 404, Code: "Unknown.Code"}, Error_AI_Upstream_Error},
		{"server_error", &ark.UpstreamError{Status: 500, Code: "InternalError"}, Error_AI_Upstream_Error},
		{"not_configured", ark.ErrNotConfigured, Error_AI_Config_Missing},
		{"breaker_open", ark.ErrBreakerOpen, Error_AI_Upstream_Timeout},
		{"wrapped_network", fmt.Errorf("wrap: %w", errors.New("dial timeout")), Error_AI_Upstream_Timeout},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, msg := map_ark_error(c.err)
			if code != c.wantCode {
				t.Fatalf("code=%s want=%s", code, c.wantCode)
			}
			if msg == "" {
				t.Fatal("message 不应为空")
			}
		})
	}
}
