import { requestClient } from '#/api/request';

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
 * 这里不使用 baseRequestClient：刷新失败时同样需要走统一的错误处理，
 * 并且刷新接口把 refreshToken 放在请求体里，而不是依赖 Cookie。
 */
export async function refreshTokenApi(refreshToken: string) {
  return requestClient.post<AuthApi.RefreshResult>(
    '/auth/refresh',
    { refreshToken },
    { responseReturn: 'data' },
  );
}

/**
 * 退出登录
 */
export async function logoutApi() {
  return requestClient.post('/auth/logout');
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
