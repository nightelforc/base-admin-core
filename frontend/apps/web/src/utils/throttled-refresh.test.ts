import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { createThrottledRefresh } from './throttled-refresh';

/** 手动控制完成时机的 Promise，用来构造“刷新还在进行中”的窗口 */
function deferred() {
  let resolve!: () => void;
  const promise = new Promise<void>((res) => {
    resolve = res;
  });
  return { promise, resolve };
}

describe('createThrottledRefresh', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it('首次调用就执行刷新', async () => {
    const refresh = vi.fn().mockResolvedValue(undefined);
    const throttled = createThrottledRefresh(refresh, 1000);

    await throttled();

    expect(refresh).toHaveBeenCalledTimes(1);
  });

  it('间隔内的重复调用被跳过', async () => {
    const refresh = vi.fn().mockResolvedValue(undefined);
    const throttled = createThrottledRefresh(refresh, 1000);

    await throttled();
    await throttled();
    await throttled();

    expect(refresh).toHaveBeenCalledTimes(1);
  });

  it('超过间隔后可以再次刷新', async () => {
    const refresh = vi.fn().mockResolvedValue(undefined);
    const throttled = createThrottledRefresh(refresh, 1000);

    await throttled();
    vi.advanceTimersByTime(1500);
    await throttled();

    expect(refresh).toHaveBeenCalledTimes(2);
  });

  it('刷新进行中的并发调用合并成一次', async () => {
    const pending = deferred();
    const refresh = vi.fn().mockImplementation(() => pending.promise);
    const throttled = createThrottledRefresh(refresh, 0);

    const first = throttled();
    const second = throttled();

    expect(refresh).toHaveBeenCalledTimes(1);

    pending.resolve();
    await Promise.all([first, second]);

    expect(refresh).toHaveBeenCalledTimes(1);
  });

  it('刷新失败不向调用方抛出，且下一轮仍会重试', async () => {
    const refresh = vi.fn().mockRejectedValue(new Error('权限码接口 500'));
    const throttled = createThrottledRefresh(refresh, 1000);

    await expect(throttled()).resolves.toBeUndefined();

    vi.advanceTimersByTime(1500);
    await expect(throttled()).resolves.toBeUndefined();

    expect(refresh).toHaveBeenCalledTimes(2);
  });
});
