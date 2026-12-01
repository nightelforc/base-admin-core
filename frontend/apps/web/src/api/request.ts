/**
 * 该文件可自行根据业务逻辑进行调整
 */
import type { RequestClientOptions } from '@vben/request';

import { useAppConfig } from '@vben/hooks';
import { preferences } from '@vben/preferences';
import {
  authenticateResponseInterceptor,
  defaultResponseInterceptor,
  errorMessageResponseInterceptor,
  RequestClient,
} from '@vben/request';
import { useAccessStore } from '@vben/stores';

import { message } from '#/adapter/naive';
import { useAuthStore } from '#/store';

import { refreshTokenApi } from './core';

const { apiURL } = useAppConfig(import.meta.env, import.meta.env.PROD);

type SharedSession = { accessToken: string; refreshToken: string };

type ChannelMessage =
  | { session: SharedSession; type: 'session' }
  | { type: 'who' };

/**
 * 跨标签页的令牌交接。
 *
 * 同一浏览器里的多个标签页共享登录态，但各自持有内存中的 Pinia 副本。一个标签页
 * 刷新后，其余标签页必须换用新令牌；否则它们会拿已经失效的旧刷新令牌再刷一次，
 * 服务端会按重放处理并吊销会话。
 */
const refreshChannel: BroadcastChannel | null =
  typeof BroadcastChannel === 'undefined'
    ? null
    : new BroadcastChannel('base-admin:token-refresh');

function currentSharedSession(): null | SharedSession {
  try {
    const accessStore = useAccessStore();
    if (!accessStore.refreshToken) {
      return null;
    }
    return {
      accessToken: accessStore.accessToken ?? '',
      refreshToken: accessStore.refreshToken,
    };
  } catch {
    // Pinia 尚未初始化（例如模块加载阶段）时无可分享的会话。
    return null;
  }
}

function adoptSession(session: SharedSession) {
  const accessStore = useAccessStore();
  accessStore.setAccessToken(session.accessToken);
  accessStore.setRefreshToken(session.refreshToken);
}

refreshChannel?.addEventListener(
  'message',
  (event: MessageEvent<ChannelMessage>) => {
    const data = event.data;
    if (data?.type === 'who') {
      const session = currentSharedSession();
      if (session) {
        refreshChannel?.postMessage({ session, type: 'session' });
      }
      return;
    }
    if (data?.type === 'session' && data.session?.refreshToken) {
      adoptSession(data.session);
    }
  },
);

/** 询问其他标签页是否持有更新的令牌；没有响应就认为本页应自行刷新。 */
function askPeerSession(): Promise<null | SharedSession> {
  if (!refreshChannel) {
    return Promise.resolve(null);
  }
  return new Promise((resolve) => {
    const finish = (session: null | SharedSession) => {
      clearTimeout(timer);
      refreshChannel?.removeEventListener('message', onMessage);
      resolve(session);
    };
    function onMessage(event: MessageEvent<ChannelMessage>) {
      if (event.data?.type === 'session' && event.data.session?.refreshToken) {
        finish(event.data.session);
      }
    }
    const timer = setTimeout(() => finish(null), 100);
    refreshChannel?.addEventListener('message', onMessage);
    refreshChannel?.postMessage({ type: 'who' });
  });
}

function createRequestClient(baseURL: string, options?: RequestClientOptions) {
  const client = new RequestClient({
    ...options,
    baseURL,
  });

  /**
   * 重新认证逻辑
   *
   * 只做本地清理，不再请求 /auth/logout：此刻凭据已经失效，那次请求只会
   * 再产生一个 401。请求库调用本函数前已经复位 isRefreshing，但“不再发
   * 意料之外的 HTTP 请求”能让这段逻辑彻底不依赖那个时序。
   */
  async function doReAuthenticate(error?: unknown) {
    const status =
      (error as { response?: { status?: number } })?.response?.status ??
      (error as { status?: number })?.status;

    // 只有服务端明确表示“这枚凭据不再有效”时才清理登录态。
    // 5xx、断网、超时说明结果未知，保留 refreshToken 等下一次请求重试，
    // 否则一次 Redis 抖动就会把所有在线用户踢下线。
    if (status !== 401 && status !== 403) {
      return;
    }

    console.warn('Access token or refresh token is invalid or expired. ');
    const accessStore = useAccessStore();
    const authStore = useAuthStore();
    accessStore.setAccessToken(null);
    accessStore.setRefreshToken(null);

    if (
      preferences.app.loginExpiredMode === 'modal' &&
      accessStore.isAccessChecked
    ) {
      accessStore.setLoginExpired(true);
      return;
    }

    await authStore.logoutLocal();
  }

  /**
   * 刷新token逻辑
   *
   * 刷新是串行的：先跨标签页互斥，再询问对端是否已有新令牌，最后才向服务端换取。
   * 服务端把刷新令牌当一次性凭据，任何一次"用旧票再刷"都可能被判为重放。
   */
  async function doRefreshToken() {
    const accessStore = useAccessStore();
    const staleRefreshToken = accessStore.refreshToken;
    if (!staleRefreshToken) {
      // 没有可用的刷新令牌等价于凭据失效，带上 status 让上游直接清理登录态，
      // 而不是被当成“服务暂时不可用”保留下来反复重试。
      const error = new Error('刷新令牌不存在') as Error & { status?: number };
      error.status = 401;
      throw error;
    }

    const refresh = async () => {
      const peer = await askPeerSession();
      if (peer && peer.refreshToken !== staleRefreshToken) {
        adoptSession(peer);
        return peer.accessToken;
      }

      const { accessToken, refreshToken } =
        await refreshTokenApi(staleRefreshToken);
      const session: SharedSession = { accessToken, refreshToken };
      adoptSession(session);
      refreshChannel?.postMessage({ session, type: 'session' });
      return accessToken;
    };

    const locks =
      typeof navigator === 'undefined' ? undefined : navigator.locks;
    if (locks) {
      // 同一 origin 的所有标签页共享这把锁，避免同时拿同一枚刷新令牌换票。
      return locks.request('base-admin:token-refresh', refresh);
    }
    return refresh();
  }

  function formatToken(token: null | string) {
    return token ? `Bearer ${token}` : null;
  }

  // 请求头处理
  client.addRequestInterceptor({
    fulfilled: async (config) => {
      const accessStore = useAccessStore();

      config.headers.Authorization = formatToken(accessStore.accessToken);
      config.headers['Accept-Language'] = preferences.app.locale;
      return config;
    },
  });

  // 处理返回的响应数据格式
  client.addResponseInterceptor(
    defaultResponseInterceptor({
      codeField: 'code',
      dataField: 'data',
      successCode: 0,
    }),
  );

  // token过期的处理
  client.addResponseInterceptor(
    authenticateResponseInterceptor({
      client,
      doReAuthenticate,
      doRefreshToken,
      enableRefreshToken: preferences.app.enableRefreshToken,
      formatToken,
    }),
  );

  // 通用的错误处理,如果没有进入上面的错误处理逻辑，就会进入这里
  client.addResponseInterceptor(
    errorMessageResponseInterceptor((msg: string, error) => {
      // 这里可以根据业务进行定制,你可以拿到 error 内的信息进行定制化处理，根据不同的 code 做不同的提示，而不是直接使用 message.error 提示 msg
      // 当前mock接口返回的错误字段是 error 或者 message
      const responseData = error?.response?.data ?? {};
      const errorMessage = responseData?.error ?? responseData?.message ?? '';
      // 如果没有错误信息，则会根据状态码进行提示
      message.error(errorMessage || msg);
    }),
  );

  return client;
}

export const requestClient = createRequestClient(apiURL, {
  responseReturn: 'data',
});

/**
 * 认证专用客户端：只用于 /auth/refresh 与 /auth/logout。
 *
 * 不挂 authenticateResponseInterceptor。否则刷新接口自身返回 401 时，
 * 会被当成普通业务 401 排进“等待刷新完成”的队列，而队列的结算者正是
 * 这次刷新请求，两边互等，请求永久挂起。
 *
 * 仍然挂 defaultResponseInterceptor 解包 {code,data}；额外把 HTTP 状态码
 * 带进错误对象，因为 RequestClient.request() 默认只抛 response.data，
 * 调用方拿不到 status，无法区分“凭据失效”和“服务暂时不可用”。
 */
export const authRequestClient = new RequestClient({
  baseURL: apiURL,
  responseReturn: 'data',
});

authRequestClient.addResponseInterceptor(
  defaultResponseInterceptor({
    codeField: 'code',
    dataField: 'data',
    successCode: 0,
  }),
);

authRequestClient.addResponseInterceptor({
  rejected: (error) => {
    const status: number | undefined = error?.response?.status;
    const body = error?.response?.data;
    const normalized = new Error(
      (typeof body === 'string'
        ? body
        : body?.message ?? body?.error ?? error?.message) ?? '认证请求失败',
    );
    // 注意不要带 response 字段：RequestClient.request() 会把
    // error.response.data 当作最终错误抛出，status 会因此丢失。
    throw Object.assign(normalized, {
      code: body?.code,
      data: body,
      status,
    });
  },
});
