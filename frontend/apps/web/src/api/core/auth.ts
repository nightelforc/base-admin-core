import { authRequestClient, requestClient } from '#/api/request';

export namespace AuthApi {
  /** 登录接口参数 */
  export interface LoginParams {
    password?: string;
    username?: string;
  }

  /** 登录接口返回值 */
  export interface LoginResult {
    accessToken: string;
    expiresIn: number;
    refreshToken: string;
    tokenType: string;
  }

  /** 刷新令牌接口返回值 */
  export interface RefreshResult {
    accessToken: string;
    expiresIn: number;
    refreshToken: string;
    tokenType: string;
  }

  /** 修改密码接口参数 */
  export interface ChangePasswordParams {
    oldPassword: string;
    newPassword: string;
  }
}

/**
 * 登录
 */
export async function loginApi(data: AuthApi.LoginParams) {
  return requestClient.post<AuthApi.LoginResult>('/auth/login', data);
}

/**
 * 刷新令牌。
 *
 * 走不挂认证拦截器的客户端：刷新接口自身返回 401 时，如果再次进入
 * “401 → 排队等刷新”的状态机，就会排在自己发起的刷新后面，形成死锁。
 * 仍然经过 defaultResponseInterceptor，调用方拿到的依旧是解包后的 data。
 */
export async function refreshTokenApi(refreshToken: string) {
  return authRequestClient.post<AuthApi.RefreshResult>('/auth/refresh', {
    refreshToken,
  });
}

/**
 * 退出登录。
 *
 * 同样绕开认证拦截器：会话已经失效时登出接口必然返回 401，
 * 此时再触发一次刷新没有意义，只会在登出流程里制造新的挂起。
 * 令牌由调用方显式传入，不依赖全局登录态是否已被清理。
 */
export async function logoutApi(accessToken?: null | string) {
  return authRequestClient.post(
    '/auth/logout',
    undefined,
    accessToken
      ? { headers: { Authorization: `Bearer ${accessToken}` } }
      : undefined,
  );
}

/**
 * 修改当前账号密码。
 *
 * 后端成功后会注销该账号的全部会话（包括当前会话），
 * 因此调用方成功后需要清理本地登录态并重新登录。
 */
export async function changePasswordApi(data: AuthApi.ChangePasswordParams) {
  return requestClient.put('/auth/password', data);
}

/**
 * 获取用户权限码
 */
export async function getAccessCodesApi() {
  return requestClient.get<string[]>('/auth/codes');
}
