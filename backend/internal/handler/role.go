package handler

import (
	"github.com/gin-gonic/gin"

	"github.com/nightelforc/base-admin-core/backend/internal/service"
	"github.com/nightelforc/base-admin-core/backend/pkg/response"
)

type roleRequest struct {
	Code        string `json:"code" binding:"required,min=2,max=64"`
	Name        string `json:"name" binding:"required,min=2,max=64"`
	Description string `json:"description" binding:"max=255"`
	Sort        int    `json:"sort"`
	Status      *int16 `json:"status"`
}

type assignMenusRequest struct {
	MenuIDs []int64 `json:"menuIds"`
}

// ListRoles 返回一页角色。
func (h *Handler) ListRoles(c *gin.Context) {
	page, pageSize := pagination(c)

	items, total, err := h.Roles.List(c.Request.Context(), c.Query("keyword"), statusFilter(c), page, pageSize)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, response.NewPage(items, total, page, pageSize))
}

// RoleOptions 返回启用中的角色，供下拉选择。
func (h *Handler) RoleOptions(c *gin.Context) {
	options, err := h.Roles.Options(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, options)
}

// CreateRole 创建角色。
func (h *Handler) CreateRole(c *gin.Context) {
	var request roleRequest
	if err := response.BindJSON(c, &request); err != nil {
		response.Fail(c, err)
		return
	}

	status := int16(1)
	if request.Status != nil {
		status = *request.Status
	}

	id, err := h.Roles.Create(c.Request.Context(), service.RoleInput{
		Code:        request.Code,
		Name:        request.Name,
		Description: request.Description,
		Sort:        request.Sort,
		Status:      status,
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, gin.H{"id": id})
}

// CopyRole 以现有角色为模板创建新角色，并原样复制它的菜单授权。
func (h *Handler) CopyRole(c *gin.Context) {
	id, err := idParam(c)
	if err != nil {
		response.Fail(c, err)
		return
	}

	var request roleRequest
	if err := response.BindJSON(c, &request); err != nil {
		response.Fail(c, err)
		return
	}

	caller, err := serviceActor(c)
	if err != nil {
		response.Fail(c, err)
		return
	}

	status := int16(1)
	if request.Status != nil {
		status = *request.Status
	}

	newID, err := h.Roles.Copy(c.Request.Context(), caller, id, service.RoleInput{
		Code:        request.Code,
		Name:        request.Name,
		Description: request.Description,
		Sort:        request.Sort,
		Status:      status,
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, gin.H{"id": newID})
}

// UpdateRole 修改角色。
func (h *Handler) UpdateRole(c *gin.Context) {
	id, err := idParam(c)
	if err != nil {
		response.Fail(c, err)
		return
	}

	var request roleRequest
	if err := response.BindJSON(c, &request); err != nil {
		response.Fail(c, err)
		return
	}

	status := int16(1)
	if request.Status != nil {
		status = *request.Status
	}

	if err := h.Roles.Update(c.Request.Context(), id, service.RoleInput{
		Code:        request.Code,
		Name:        request.Name,
		Description: request.Description,
		Sort:        request.Sort,
		Status:      status,
	}); err != nil {
		response.Fail(c, err)
		return
	}
	response.NoContent(c)
}

// DeleteRole 删除非内置且没有成员的角色。
func (h *Handler) DeleteRole(c *gin.Context) {
	id, err := idParam(c)
	if err != nil {
		response.Fail(c, err)
		return
	}

	if err := h.Roles.Delete(c.Request.Context(), id); err != nil {
		response.Fail(c, err)
		return
	}
	response.NoContent(c)
}

// RoleMenus 返回授权抽屉需要的数据：完整菜单树 + 该角色已勾选的菜单 ID。
//
// 树和已选项一次返回，前端不必再借 /menus/tree（那里要求菜单列表权限），
// 于是"能分配权限"不再隐含"能看菜单管理"。
func (h *Handler) RoleMenus(c *gin.Context) {
	id, err := idParam(c)
	if err != nil {
		response.Fail(c, err)
		return
	}

	tree, err := h.Menus.Tree(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	checkedKeys, err := h.Roles.MenuIDs(c.Request.Context(), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"menus": tree, "checkedKeys": checkedKeys})
}

// AssignRoleMenus 覆盖式替换角色的菜单授权。
func (h *Handler) AssignRoleMenus(c *gin.Context) {
	id, err := idParam(c)
	if err != nil {
		response.Fail(c, err)
		return
	}

	var request assignMenusRequest
	if err := response.BindJSON(c, &request); err != nil {
		response.Fail(c, err)
		return
	}

	caller, err := serviceActor(c)
	if err != nil {
		response.Fail(c, err)
		return
	}

	if err := h.Roles.AssignMenus(c.Request.Context(), caller, id, request.MenuIDs); err != nil {
		response.Fail(c, err)
		return
	}
	response.NoContent(c)
}
