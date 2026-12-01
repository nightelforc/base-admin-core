import type { AxiosRequestConfig } from 'axios';

import MockAdapter from 'axios-mock-adapter';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import {
  authenticateResponseInterceptor,
  defaultResponseInterceptor,
} from './preset-interceptors';
import { RequestClient } from './request-client';

// preset-interceptors 依赖 $t 生成 HTTP 错误文案，这里只需要它可调用
vi.mock('@vben/locales', () => ({
  $t: (key: string) => key,
}));

/**
 * 手写 deferred：测试需要精确控制“刷新请求什么时候完成”，
 * 以便模拟刷新进行中到来的并发 401。
 */
function defer<T>() {
  let resolve: (value: PromiseLike<T> | T) => void = () => {};
  let reject: (reason?: unknown) => void = () => {};
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, reject, resolve };
}

/** 给请求加超时保护：永久挂起的回归会以清晰的报错失败，而不是一直等到用例超时。 */
function withTimeout<T>(promise: Promise<T>, ms = 800) {
  return Promise.race<T>([
    promise,
    new Promise<T>((_resolve, reject) => {
      setTimeout(() => reject(new Error(`请求在 ${ms}ms 内没有结束`)), ms);
    }),
  ]);
}

describe('authenticateResponseInterceptor', () => {
  let client: RequestClient;
  let mock: MockAdapter;
  let doRefreshToken: ReturnType<typeof vi.fn>;
  let doReAuthenticate: ReturnType<typeof vi.fn>;
  let refreshingDuringReAuthenticate: boolean | undefined;

  beforeEach(() => {
    client = new RequestClient({
      baseURL: 'http://api.test',
      responseReturn: 'data',
    });
    mock = new MockAdapter(client.instance);
    doRefreshToken = vi.fn();
    refreshingDuringReAuthenticate = undefined;
    doReAuthenticate = vi.fn(() => {
      // 记录重新认证发生时刷新状态机的状态：
      // 如果此时仍为 true，说明重新认证流程里的请求会排进无人结算的队列
      refreshingDuringReAuthenticate = client.isRefreshing;
      return Promise.resolve();
    });

    client.addResponseInterceptor(
      defaultResponseInterceptor({
        codeField: 'code',
        dataField: 'data',
        successCode: 0,
      }),
    );
    client.addResponseInterceptor(
      authenticateResponseInterceptor({
        client,
        doReAuthenticate,
        doRefreshToken,
        enableRefreshToken: true,
        formatToken: (token: string) => (token ? `Bearer ${token}` : null),
      }),
    );
  });

  afterEach(() => {
    mock.reset();
    vi.restoreAllMocks();
  });

  it('刷新令牌返回 401 时原请求必须结束，并且状态机复位', async () => {
    mock.onGet('/orders').reply(401);
    const refreshError = Object.assign(new Error('refresh 401'), {
      status: 401,
    });
    doRefreshToken.mockRejectedValue(refreshError);

    await expect(withTimeout(client.get('/orders'))).rejects.toBe(refreshError);

    expect(doRefreshToken).toHaveBeenCalledTimes(1);
    expect(doReAuthenticate).toHaveBeenCalledTimes(1);
    expect(doReAuthenticate).toHaveBeenCalledWith(refreshError);
    // 两个状态必须复位，否则后续 401 会继续排队而不是发起新的刷新
    expect(refreshingDuringReAuthenticate).toBe(false);
    expect(client.isRefreshing).toBe(false);
    expect(client.refreshTokenQueue).toHaveLength(0);
  });

  it('并发 401 只刷新一次，全部请求都带新令牌重试', async () => {
    const seenAuthorization: (string | undefined)[] = [];
    const captureAuthorization = (config: AxiosRequestConfig) => {
      const authorization = config.headers?.Authorization;
      seenAuthorization.push(
        typeof authorization === 'string' ? authorization : undefined,
      );
      return [200, { code: 0, data: 'ok' }] as [number, unknown];
    };

    mock.onGet('/a').replyOnce(401).onGet('/a').reply(captureAuthorization);
    mock.onGet('/b').replyOnce(401).onGet('/b').reply(captureAuthorization);

    const refresh = defer<string>();
    doRefreshToken.mockReturnValue(refresh.promise);

    const first = client.get('/a');
    await vi.waitFor(() => expect(doRefreshToken).toHaveBeenCalledTimes(1));
    expect(client.isRefreshing).toBe(true);

    // 刷新进行中到来的第二个 401 应该排队，而不是自己再刷一次
    const second = client.get('/b');
    await vi.waitFor(() => expect(client.refreshTokenQueue).toHaveLength(1));

    refresh.resolve('new-token');

    await expect(first).resolves.toBe('ok');
    await expect(second).resolves.toBe('ok');
    expect(doRefreshToken).toHaveBeenCalledTimes(1);
    expect(seenAuthorization).toEqual(['Bearer new-token', 'Bearer new-token']);
  });

  it('刷新失败时排队请求被拒绝，不会用空令牌重试', async () => {
    mock.onGet('/a').reply(401);
    mock.onGet('/b').reply(401);

    const refresh = defer<string>();
    doRefreshToken.mockReturnValue(refresh.promise);

    const first = client.get('/a').catch((error: unknown) => error);
    await vi.waitFor(() => expect(doRefreshToken).toHaveBeenCalledTimes(1));

    const second = client.get('/b').catch((error: unknown) => error);
    await vi.waitFor(() => expect(client.refreshTokenQueue).toHaveLength(1));

    const refreshError = new Error('refresh failed');
    refresh.reject(refreshError);

    await expect(withTimeout(first)).resolves.toBe(refreshError);
    await expect(withTimeout(second)).resolves.toBe(refreshError);

    expect(client.isRefreshing).toBe(false);
    expect(client.refreshTokenQueue).toHaveLength(0);
    // 第一个请求只发了一次（没有空令牌重试）
    expect(mock.history.get).toHaveLength(2);
  });
});
