import { requestClient } from '#/api/request';

export namespace SystemMenuApi {
  export type MenuType = 'button' | 'catalog' | 'embedded' | 'link' | 'menu';

  export interface Menu {
    affixTab: boolean;
    builtIn: boolean;
    children?: Menu[];
    component: string;
    createdAt: string;
    icon: string;
    id: number;
    keepAlive: boolean;
    link: string;
    name: string;
    parentId: number;
    path: string;
    permission: string;
    redirect: string;
    sort: number;
    status: number;
    title: string;
    type: MenuType;
    visible: boolean;
  }

  /** 只能调整展示字段；菜单结构由 seed/代码维护。 */
  export interface DisplayParams {
    sort: number;
    title: string;
    visible: boolean;
  }
}

export async function getMenuTreeApi() {
  return requestClient.get<SystemMenuApi.Menu[]>('/menus/tree');
}

export async function updateMenuApi(
  id: number,
  data: SystemMenuApi.DisplayParams,
) {
  return requestClient.put(`/menus/${id}`, data);
}
