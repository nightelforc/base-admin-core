import type { PageResult } from '../types';
import type { SystemMenuApi } from './menu';

import { requestClient } from '#/api/request';

export namespace SystemRoleApi {
  export interface Role {
    builtIn: boolean;
    code: string;
    createdAt: string;
    description: string;
    id: number;
    name: string;
    sort: number;
    status: number;
    userCount: number;
  }

  export interface Option {
    code: string;
    id: number;
    name: string;
  }

  export interface Query {
    keyword?: string;
    page?: number;
    pageSize?: number;
    status?: number;
  }

  export interface Params {
    code: string;
    description?: string;
    name: string;
    sort?: number;
    status?: number;
  }

  /** 授权抽屉的一次性数据：完整菜单树 + 当前角色已勾选的节点。 */
  export interface RoleMenus {
    checkedKeys: number[];
    menus: SystemMenuApi.Menu[];
  }
}

export async function getRoleListApi(params: SystemRoleApi.Query) {
  return requestClient.get<PageResult<SystemRoleApi.Role>>('/roles', {
    params,
  });
}

export async function getRoleOptionsApi() {
  return requestClient.get<SystemRoleApi.Option[]>('/roles/options');
}

export async function createRoleApi(data: SystemRoleApi.Params) {
  return requestClient.post<{ id: number }>('/roles', data);
}

/** 复制角色：以源角色的菜单授权为模板创建新角色。 */
export async function copyRoleApi(id: number, data: SystemRoleApi.Params) {
  return requestClient.post<{ id: number }>(`/roles/${id}/copy`, data);
}

export async function updateRoleApi(id: number, data: SystemRoleApi.Params) {
  return requestClient.put(`/roles/${id}`, data);
}

export async function deleteRoleApi(id: number) {
  return requestClient.delete(`/roles/${id}`);
}

export async function getRoleMenusApi(id: number) {
  return requestClient.get<SystemRoleApi.RoleMenus>(`/roles/${id}/menus`);
}

export async function assignRoleMenusApi(id: number, menuIds: number[]) {
  return requestClient.put(`/roles/${id}/menus`, { menuIds });
}
