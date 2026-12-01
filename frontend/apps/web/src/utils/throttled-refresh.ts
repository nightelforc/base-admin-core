type RefreshTask<T> = () => Promise<T>;

/**
 * 受控刷新的节流器。
 *
 * 一次页面操作可能同时触发多个「权限被拒」，前端因此需要重新取一次授权。
 * 这里的语义是：间隔内的重复请求直接跳过，同一时刻只跑一个任务。
 *
 * 刷新失败静默吞掉——调用方要处理的是自己那个失败请求，而不是刷新本身，
 * 让刷新异常穿透会让一次 403 变成一次未捕获的拒绝。
 * @param refresh 真正执行刷新的任务
 * @param minIntervalMs 两次刷新之间的最小间隔（毫秒）
 * @returns 触发一次刷新（必要时是空操作）
 */
export function createThrottledRefresh<T>(
  refresh: RefreshTask<T>,
  minIntervalMs = 5000,
): () => Promise<void> {
  let lastRun = 0;
  let running: Promise<void> | undefined;

  return async function throttledRefresh(): Promise<void> {
    if (running) {
      return running;
    }

    if (Date.now() - lastRun < minIntervalMs) {
      return;
    }

    lastRun = Date.now();
    running = (async () => {
      try {
        await refresh();
      } catch {
        // 刷新失败不影响调用方，本次拒绝仍由业务侧处理
      } finally {
        running = undefined;
      }
    })();

    return running;
  };
}
