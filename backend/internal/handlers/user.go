package handlers

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/OWLGIANT/assistant/internal/config"
	"github.com/OWLGIANT/assistant/internal/models"
	"github.com/OWLGIANT/assistant/internal/services"
	"github.com/OWLGIANT/assistant/internal/store"
	"github.com/OWLGIANT/assistant/pkg/email"
	"github.com/gin-gonic/gin"
)

// UserHandler 用户处理器。
type UserHandler struct {
	svc *services.UserService
	cfg *config.Settings
}

// NewUserHandler 创建用户处理器。
func NewUserHandler(st *store.Store, cfg *config.Settings) *UserHandler {
	return &UserHandler{svc: services.NewUserService(st, cfg), cfg: cfg}
}

// RegisterRequest 注册请求
type RegisterRequest struct {
	Email    string `json:"email" binding:"required,email"`           // 邮箱地址
	Password string `json:"password" binding:"required,min=8,max=64"` // 密码（8-64位）
	Lang     string `json:"lang"`                                     // 语言偏好
	Code     string `json:"code"`                                     // 邮箱验证码（邮件服务启用时必填）
}

// LoginRequest 登录请求
type LoginRequest struct {
	Email    string `json:"email" binding:"required,email"` // 邮箱地址
	Password string `json:"password" binding:"required"`    // 密码
}

// EmailCodeRequest 发送邮箱验证码请求
type EmailCodeRequest struct {
	Email string `json:"email" binding:"required,email"` // 邮箱地址
}

// UserConfig 用户侧公开配置，前端据此感知可选功能是否启用。
// @Summary 用户侧配置
// @Description 返回注册相关功能的启用状态
// @Tags 用户
// @Produce json
// @Success 200 {object} map[string]bool "email_verification_enabled: 注册是否需要邮箱验证码"
// @Router /api/v1/user/config [get]
func (h *UserHandler) UserConfig(c *gin.Context) {
	// 服务端默认模型（LLM_PROVIDER/LLM_MODEL 环境变量）：展示在聊天模型选择器的"默认"项里。
	defaultModel := gin.H{"configured": false}
	if h.cfg.LLMModel != "" && h.cfg.LLMBaseURL != "" {
		defaultModel = gin.H{
			"configured": true,
			"provider":   h.cfg.LLMProvider,
			"model":      h.cfg.LLMModel,
		}
	}
	c.JSON(http.StatusOK, gin.H{
		"email_verification_enabled": h.svc.EmailVerificationEnabled(),
		"email_delivery_available":   h.svc.EmailDeliveryAvailable(),
		"default_model":              defaultModel,
	})
}

// SendEmailCode 发送注册邮箱验证码
// @Summary 发送注册验证码
// @Description 向邮箱发送 6 位数字验证码；同一邮箱 60 秒内限发一次，每小时最多 5 次
// @Tags 用户
// @Accept json
// @Produce json
// @Param request body EmailCodeRequest true "邮箱地址"
// @Success 200 {object} map[string]interface{} "message: 发送提示, retry_after: 距下次可发送的秒数"
// @Failure 400 {object} map[string]string "邮件服务未配置或发送失败"
// @Failure 422 {object} map[string]string "参数错误"
// @Failure 429 {object} map[string]string "发送过于频繁"
// @Router /api/v1/user/email/code [post]
func (h *UserHandler) SendEmailCode(c *gin.Context) {
	var req EmailCodeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": err.Error()})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()
	retryAfter, err := h.svc.SendEmailCode(ctx, req.Email)
	if err != nil {
		status, detail := mapUserError(err)
		if retryAfter > 0 {
			c.JSON(status, gin.H{"detail": detail, "retry_after": retryAfter})
			return
		}
		c.JSON(status, gin.H{"detail": detail})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"message":     "验证码已发送，请查收邮件",
		"retry_after": int(email.ResendInterval.Seconds()),
	})
}

// mapUserError 把 service 层错误映射为 HTTP 状态码与用户提示。
func mapUserError(err error) (int, string) {
	message := err.Error()
	switch {
	case errors.Is(err, services.ErrEmailUnavailable):
		return http.StatusServiceUnavailable, message
	case errors.Is(err, services.ErrEmailSendFailed):
		return http.StatusBadGateway, message
	case errors.Is(err, services.ErrInvalidUserSettings), errors.Is(err, services.ErrCurrentPassword):
		return http.StatusUnprocessableEntity, message
	case errors.Is(err, services.ErrUserNotFound):
		return http.StatusNotFound, message
	case errors.Is(err, store.ErrChatChanged):
		return http.StatusConflict, message
	case errors.Is(err, services.ErrEmailExists):
		return http.StatusConflict, message
	case errors.Is(err, services.ErrCodeInvalid),
		errors.Is(err, email.ErrCodeExpired),
		errors.Is(err, email.ErrCodeMismatch),
		errors.Is(err, email.ErrCodeLocked):
		return http.StatusUnprocessableEntity, message
	case errors.Is(err, email.ErrTooFrequent),
		errors.Is(err, email.ErrHourlyLimit):
		return http.StatusTooManyRequests, message
	default:
		return http.StatusInternalServerError, message
	}
}

// Register 用户注册
// @Summary 用户注册
// @Description 创建新用户账号；邮件服务启用时必须携带邮箱验证码
// @Tags 用户
// @Accept json
// @Produce json
// @Param request body RegisterRequest true "注册信息"
// @Success 200 {object} map[string]interface{} "id: 用户ID, email: 邮箱, lang: 语言, created_at: 创建时间, updated_at: 更新时间"
// @Failure 409 {object} map[string]string "邮箱已存在"
// @Failure 422 {object} map[string]string "参数错误或验证码错误"
// @Failure 500 {object} map[string]string "服务器内部错误"
// @Router /api/v1/user/register [post]
func (h *UserHandler) Register(c *gin.Context) {
	var req RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": err.Error()})
		return
	}
	user, err := h.svc.Register(req.Email, req.Password, req.Lang, req.Code)
	if err != nil {
		status, detail := mapUserError(err)
		c.JSON(status, gin.H{"detail": detail})
		return
	}
	c.JSON(http.StatusOK, userResponse(user))
}

// Login 用户登录，成功后签发登录令牌
// @Summary 用户登录
// @Description 使用邮箱和密码登录，返回用户信息与登录令牌
// @Tags 用户
// @Accept json
// @Produce json
// @Param request body LoginRequest true "登录信息"
// @Success 200 {object} map[string]interface{} "user: 用户信息, token: 登录令牌, expires_in_hours: 有效期（小时）"
// @Failure 401 {object} map[string]string "认证失败"
// @Failure 422 {object} map[string]string "参数错误"
// @Router /api/v1/user/login [post]
func (h *UserHandler) Login(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": err.Error()})
		return
	}
	user, token, err := h.svc.Login(req.Email, req.Password)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"detail": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"user":             userResponse(user),
		"token":            token,
		"expires_in_hours": int(h.svc.SessionTTL().Hours()),
	})
}

// Logout 退出登录，注销当前令牌
// @Summary 退出登录
// @Tags 用户
// @Produce json
// @Success 200 {object} map[string]string "message: 已退出登录"
// @Router /api/v1/user/logout [post]
func (h *UserHandler) Logout(c *gin.Context) {
	if err := h.svc.Logout(CurrentTokenHash(c)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "已退出登录"})
}

// GetMe 查询当前登录用户
// @Summary 获取当前用户信息
// @Tags 用户
// @Produce json
// @Success 200 {object} map[string]interface{} "id: 用户ID, email: 邮箱, lang: 语言, created_at: 创建时间, updated_at: 更新时间"
// @Failure 401 {object} map[string]string "未登录"
// @Router /api/v1/user/me [get]
func (h *UserHandler) GetMe(c *gin.Context) {
	user, err := h.svc.Get(CurrentUserID(c))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"detail": err.Error()})
		return
	}
	c.JSON(http.StatusOK, userResponse(user))
}

// UpdateMe 更新当前登录用户
// @Summary 更新当前用户信息
// @Description 更新当前用户的密码、语言、界面偏好、默认模型和内容安全审核设置
// @Tags 用户
// @Accept json
// @Produce json
// @Param request body services.UserUpdate true "更新信息"
// @Success 200 {object} map[string]interface{} "id: 用户ID, email: 邮箱, lang: 语言, created_at: 创建时间, updated_at: 更新时间"
// @Failure 404 {object} map[string]string "用户不存在"
// @Failure 422 {object} map[string]string "参数错误"
// @Router /api/v1/user/me [patch]
func (h *UserHandler) UpdateMe(c *gin.Context) {
	var req services.UserUpdate
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": err.Error()})
		return
	}
	user, err := h.svc.Update(CurrentUserID(c), req, CurrentTokenHash(c))
	if err != nil {
		status, message := mapUserError(err)
		c.JSON(status, gin.H{"detail": message})
		return
	}
	c.JSON(http.StatusOK, userResponse(user))
}

// DeleteMe 注销当前登录用户
// @Summary 删除当前用户
// @Description 注销当前登录的用户账号
// @Tags 用户
// @Produce json
// @Success 200 {object} map[string]string "message: 用户已注销"
// @Failure 404 {object} map[string]string "用户不存在"
// @Router /api/v1/user/me [delete]
func (h *UserHandler) DeleteMe(c *gin.Context) {
	if err := h.svc.Delete(CurrentUserID(c)); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"detail": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "用户已注销"})
}

func userResponse(u *models.User) gin.H {
	return gin.H{
		"id":                     u.ID,
		"email":                  u.Email,
		"lang":                   u.Lang,
		"theme":                  u.Theme,
		"send_key":               u.SendKey,
		"content_safety_enabled": u.ContentSafetyEnabled,
		"default_model_id":       u.DefaultModelID,
		"created_at":             u.CreatedAt,
		"updated_at":             u.UpdatedAt,
	}
}

func (h *UserHandler) Notifications(c *gin.Context) {
	before, err := strconv.ParseInt(c.DefaultQuery("before", "0"), 10, 64)
	if err != nil || before < 0 {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "无效分页"})
		return
	}
	items, unread, err := h.svc.ListNotifications(CurrentUserID(c), before, 30, c.Query("unread") == "true")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": "加载消息失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "unread": unread})
}

func (h *UserHandler) UnreadNotifications(c *gin.Context) {
	n, err := h.svc.UnreadNotifications(CurrentUserID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": "加载未读数失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"unread": n})
}

func (h *UserHandler) ReadNotifications(c *gin.Context) {
	var req struct {
		ID      int64 `json:"id"`
		Through int64 `json:"through"`
	}
	if c.ShouldBindJSON(&req) != nil || (req.ID > 0) == (req.Through > 0) {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": "请选择需要标记的消息"})
		return
	}
	if err := h.svc.ReadNotifications(CurrentUserID(c), req.ID, req.Through); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": "标记消息失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "已读"})
}
