package handler

import (
	"github.com/gin-gonic/gin"

	"github.com/nightelforc/base-admin-core/backend/internal/service"
	"github.com/nightelforc/base-admin-core/backend/pkg/response"
)

type loginRequest struct {
	Username string `json:"username" binding:"required,min=1,max=64"`
	Password string `json:"password" binding:"required,min=1,max=128"`
}

type refreshRequest struct {
	RefreshToken string `json:"refreshToken" binding:"required"`
}

type profileRequest struct {
	Nickname string `json:"nickname" binding:"max=64"`
	Email    string `json:"email" binding:"omitempty,email,max=128"`
	Phone    string `json:"phone" binding:"max=32"`
}

type passwordRequest struct {
	OldPassword string `json:"oldPassword" binding:"required"`
	NewPassword string `json:"newPassword" binding:"required,min=8,max=72"`
}

// Login 校验账号凭证并返回一对令牌。
func (h *Handler) Login(c *gin.Context) {
	var request loginRequest
	if err := response.BindJSON(c, &request); err != nil {
		response.Fail(c, err)
		return
	}

	pair, err := h.Auth.Login(c.Request.Context(), service.LoginInput{
		Username:  request.Username,
		Password:  request.Password,
		IP:        c.ClientIP(),
		UserAgent: c.Request.UserAgent(),
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, pair)
}

// Refresh 用刷新令牌换取一对新令牌。
func (h *Handler) Refresh(c *gin.Context) {
	var request refreshRequest
	if err := response.BindJSON(c, &request); err != nil {
		response.Fail(c, err)
		return
	}

	pair, err := h.Auth.Refresh(c.Request.Context(), request.RefreshToken, c.ClientIP(), c.Request.UserAgent())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, pair)
}

// Logout 注销当前会话。
func (h *Handler) Logout(c *gin.Context) {
	principal, err := actor(c)
	if err != nil {
		response.Fail(c, err)
		return
	}

	if err := h.Auth.Logout(c.Request.Context(), principal.SessionID); err != nil {
		response.Fail(c, err)
		return
	}
	response.NoContent(c)
}

// Profile 返回当前账号的身份信息。
func (h *Handler) Profile(c *gin.Context) {
	principal, err := actor(c)
	if err != nil {
		response.Fail(c, err)
		return
	}

	profile, err := h.Auth.Profile(c.Request.Context(), principal.UserID)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, profile)
}

// UpdateProfile 修改当前账号自己的资料字段。
func (h *Handler) UpdateProfile(c *gin.Context) {
	principal, err := actor(c)
	if err != nil {
		response.Fail(c, err)
		return
	}

	var request profileRequest
	if err := response.BindJSON(c, &request); err != nil {
		response.Fail(c, err)
		return
	}

	profile, err := h.Auth.UpdateProfile(c.Request.Context(), principal.UserID, request.Nickname, request.Email, request.Phone)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, profile)
}

// ChangePassword 更新当前账号的密码，并注销其他会话。
func (h *Handler) ChangePassword(c *gin.Context) {
	principal, err := actor(c)
	if err != nil {
		response.Fail(c, err)
		return
	}

	var request passwordRequest
	if err := response.BindJSON(c, &request); err != nil {
		response.Fail(c, err)
		return
	}

	if err := h.Auth.ChangePassword(c.Request.Context(), principal.UserID, request.OldPassword, request.NewPassword); err != nil {
		response.Fail(c, err)
		return
	}
	response.NoContent(c)
}

// AccessCodes 返回当前账号拥有的权限码，前端据此隐藏调用方无权执行的操作。
func (h *Handler) AccessCodes(c *gin.Context) {
	principal, err := actor(c)
	if err != nil {
		response.Fail(c, err)
		return
	}

	codes, err := h.Menus.PermissionCodesFor(c.Request.Context(), principal.UserID)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, codes)
}

// RouteMenus 返回前端路由用于渲染的路由记录。
func (h *Handler) RouteMenus(c *gin.Context) {
	principal, err := actor(c)
	if err != nil {
		response.Fail(c, err)
		return
	}

	routes, err := h.Menus.Routes(c.Request.Context(), principal.UserID)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, routes)
}
