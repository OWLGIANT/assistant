package handlers

import (
	"net/http"

	"github.com/OWLGIANT/assistant/internal/models"
	"github.com/OWLGIANT/assistant/internal/services"
	"github.com/OWLGIANT/assistant/internal/store"
	"github.com/gin-gonic/gin"
)

// UserHandler 用户处理器。
type UserHandler struct {
	svc *services.UserService
}

// NewUserHandler 创建用户处理器。
func NewUserHandler(st *store.Store) *UserHandler {
	return &UserHandler{svc: services.NewUserService(st)}
}

// RegisterRequest 注册请求
type RegisterRequest struct {
	Email    string `json:"email" binding:"required,email"`    // 邮箱地址
	Password string `json:"password" binding:"required,min=8,max=64"` // 密码（8-64位）
	Lang     string `json:"lang"`                              // 语言偏好
}

// LoginRequest 登录请求
type LoginRequest struct {
	Email    string `json:"email" binding:"required,email"` // 邮箱地址
	Password string `json:"password" binding:"required"`    // 密码
}

// UpdateUserRequest 更新用户请求
type UpdateUserRequest struct {
	Password *string `json:"password"` // 密码（可选）
	Lang     *string `json:"lang"`     // 语言偏好（可选）
}

// Register 用户注册
// @Summary 用户注册
// @Description 创建新用户账号
// @Tags 用户
// @Accept json
// @Produce json
// @Param request body RegisterRequest true "注册信息"
// @Success 200 {object} map[string]interface{} "id: 用户ID, email: 邮箱, lang: 语言, created_at: 创建时间, updated_at: 更新时间"
// @Failure 409 {object} map[string]string "邮箱已存在"
// @Failure 422 {object} map[string]string "参数错误"
// @Router /api/v1/user/register [post]
func (h *UserHandler) Register(c *gin.Context) {
	var req RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": err.Error()})
		return
	}
	user, err := h.svc.Register(req.Email, req.Password, req.Lang)
	if err != nil {
		c.JSON(http.StatusConflict, gin.H{"detail": err.Error()})
		return
	}
	c.JSON(http.StatusOK, userResponse(user))
}

// Login 用户登录
// @Summary 用户登录
// @Description 使用邮箱和密码登录
// @Tags 用户
// @Accept json
// @Produce json
// @Param request body LoginRequest true "登录信息"
// @Success 200 {object} map[string]interface{} "user: 用户信息"
// @Failure 401 {object} map[string]string "认证失败"
// @Failure 422 {object} map[string]string "参数错误"
// @Router /api/v1/user/login [post]
func (h *UserHandler) Login(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": err.Error()})
		return
	}
	user, err := h.svc.Login(req.Email, req.Password)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"detail": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"user": userResponse(user)})
}

// GetUser 查询用户
// @Summary 获取用户信息
// @Description 根据用户ID获取用户详细信息
// @Tags 用户
// @Produce json
// @Param user_id path string true "用户ID"
// @Success 200 {object} map[string]interface{} "id: 用户ID, email: 邮箱, lang: 语言, created_at: 创建时间, updated_at: 更新时间"
// @Failure 404 {object} map[string]string "用户不存在"
// @Router /api/v1/user/{user_id} [get]
func (h *UserHandler) GetUser(c *gin.Context) {
	user, err := h.svc.Get(c.Param("user_id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"detail": err.Error()})
		return
	}
	c.JSON(http.StatusOK, userResponse(user))
}

// UpdateUser 更新用户
// @Summary 更新用户信息
// @Description 更新用户的密码或语言偏好
// @Tags 用户
// @Accept json
// @Produce json
// @Param user_id path string true "用户ID"
// @Param request body UpdateUserRequest true "更新信息"
// @Success 200 {object} map[string]interface{} "id: 用户ID, email: 邮箱, lang: 语言, created_at: 创建时间, updated_at: 更新时间"
// @Failure 404 {object} map[string]string "用户不存在"
// @Failure 422 {object} map[string]string "参数错误"
// @Router /api/v1/user/{user_id} [patch]
func (h *UserHandler) UpdateUser(c *gin.Context) {
	var req UpdateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": err.Error()})
		return
	}
	user, err := h.svc.Update(c.Param("user_id"), req.Password, req.Lang)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"detail": err.Error()})
		return
	}
	c.JSON(http.StatusOK, userResponse(user))
}

// DeleteUser 注销用户
// @Summary 删除用户
// @Description 注销用户账号
// @Tags 用户
// @Produce json
// @Param user_id path string true "用户ID"
// @Success 200 {object} map[string]string "message: 用户已注销"
// @Failure 404 {object} map[string]string "用户不存在"
// @Router /api/v1/user/{user_id} [delete]
func (h *UserHandler) DeleteUser(c *gin.Context) {
	if err := h.svc.Delete(c.Param("user_id")); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"detail": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "用户已注销"})
}

func userResponse(u *models.User) gin.H {
	return gin.H{
		"id":         u.ID,
		"email":      u.Email,
		"lang":       u.Lang,
		"created_at": u.CreatedAt,
		"updated_at": u.UpdatedAt,
	}
}
