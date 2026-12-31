package services

import (
	"errors"
	"github.com/OWLGIANT/assistant/internal/store"
	"github.com/OWLGIANT/assistant/pkg/question"
	"gorm.io/gorm"
)

// ---------- 错误类型 ----------

func errNotFound(msg string) error      { return &httpError{status: 404, msg: msg} }
func errUnprocessable(msg string) error { return &httpError{status: 422, msg: msg} }
func errForbidden(msg string) error     { return &httpError{status: 403, msg: msg} }

// errQuota 用量超限（HTTP 429，前端据此提示升级或次日重试）。
func errQuota(msg string) error { return &httpError{status: 429, msg: msg} }

type httpError struct {
	status int
	msg    string
}

func (e *httpError) Error() string { return e.msg }

// HTTPStatus 提取业务错误对应的 HTTP 状态码。
func HTTPStatus(err error) int {
	if errors.Is(err, store.ErrKnowledgeIndexBusy) {
		return 409
	}
	if he, ok := err.(*httpError); ok {
		return he.status
	}
	if fe, ok := err.(*question.FlowError); ok {
		return fe.StatusCode
	}
	return 500
}

var _ = gorm.ErrRecordNotFound
