import type { UserInfo } from '@vben/types';

import { requestClient } from '#/api/request';

/** 后端 /auth/profile 返回的结构 */
export interface ProfileResult {
  avatar: string;
  email: string;
  homePath: string;
  nickname: string;
  phone: string;
  realName: string;
  roles: string[];
  userId: number;
  username: string;
}

/**
 * 修改个人资料接口参数
 *
 * 后端 PUT /auth/profile 只接受这三个字段，其余字段（用户名、角色）
 * 由服务端维护，不接受客户端提交。
 */
export interface UpdateProfileParams {
  email: string;
  nickname: string;
  phone: string;
}

/**
 * 获取用户信息
 *
 * 后端返回的是本系统的 profile 结构，这里转换成 vben 需要的 UserInfo，
 * 避免框架层直接依赖后端的字段命名。
 */
export async function getUserInfoApi(): Promise<UserInfo> {
  const profile = await requestClient.get<ProfileResult>('/auth/profile');

  return {
    avatar: profile.avatar,
    realName: profile.realName || profile.nickname || profile.username,
    roles: profile.roles ?? [],
    userId: String(profile.userId),
    username: profile.username,
    desc: profile.email,
    // 后端一个可访问页面都没有时返回空串，前端据此展示“无可用菜单”；
    // 不能在这里兜底到工作台，否则守卫会跳到一个该账号并不存在的路由。
    homePath: profile.homePath ?? '',
    // 访问令牌保存在 accessStore 中，这里只是类型占位。
    token: '',
  };
}

/**
 * 获取当前账号的完整资料
 *
 * 个人中心需要邮箱、手机等 getUserInfoApi 会丢弃的字段，因此单独取一份。
 */
export async function getProfileApi(): Promise<ProfileResult> {
  return requestClient.get<ProfileResult>('/auth/profile');
}

/**
 * 修改当前账号资料
 *
 * 只能改昵称、邮箱、手机。用户名与角色由服务端维护；
 * 昵称留空时服务端会回退成用户名展示。
 */
export async function updateProfileApi(
  data: UpdateProfileParams,
): Promise<ProfileResult> {
  return requestClient.put<ProfileResult>('/auth/profile', data);
}
