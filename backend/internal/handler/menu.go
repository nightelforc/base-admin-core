package handler

import (
	"github.com/gin-gonic/gin"

	"github.com/nightelforc/base-admin-core/backend/internal/service"
	"github.com/nightelforc/base-admin-core/backend/pkg/response"
)

// menuDisplayRequest 只包含展示字段。菜单的类型、路径、组件、权限码、
// 上下级和启停状态都由 seed/代码维护，接口不接受这些字段。
type menuDisplayRequest struct {
	Title   string `json:"title" binding:"required,max=64"`
	Sort    int    `json:"sort"`
	Visible *bool  `json:"visible" binding:"required"`
}

func (r menuDisplayRequest) toInput() service.MenuDisplayInput {
	visible := true
	if r.Visible != nil {
		visible = *r.Visible
	}
	return service.MenuDisplayInput{
		Title:   r.Title,
		Sort:    r.Sort,
		Visible: visible,
	}
}

// MenuTree 返回管理界面使用的完整菜单树。
func (h *Handler) MenuTree(c *gin.Context) {
	tree, err := h.Menus.Tree(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, tree)
}

// UpdateMenu 调整一条菜单的展示：标题、排序、是否显示。
func (h *Handler) UpdateMenu(c *gin.Context) {
	id, err := idParam(c)
	if err != nil {
		response.Fail(c, err)
		return
	}

	var request menuDisplayRequest
	if err := response.BindJSON(c, &request); err != nil {
		response.Fail(c, err)
		return
	}

	if err := h.Menus.UpdateDisplay(c.Request.Context(), id, request.toInput()); err != nil {
		response.Fail(c, err)
		return
	}
	response.NoContent(c)
}
