import { describe, expect, it } from 'vitest';

import { createLatestList } from './latest-list';

interface Row {
  id: number;
}

interface Deferred<T> {
  promise: Promise<T>;
  reject: (reason?: unknown) => void;
  resolve: (value: T) => void;
}

function defer<T>(): Deferred<T> {
  let reject: (reason?: unknown) => void = () => {};
  let resolve: (value: T) => void = () => {};
  const promise = new Promise<T>((res, rej) => {
    reject = rej;
    resolve = res;
  });

  return { promise, reject, resolve };
}

function take<T>(list: T[], index: number): T {
  const value = list[index];
  if (value === undefined) {
    throw new Error(`没有第 ${index} 次请求`);
  }

  return value;
}

/** 与四个列表页的 loadData 同构：条件同步改、结果异步回。 */
function createPagedList() {
  const pending: Deferred<{ list: Row[]; total: number }>[] = [];
  const list = createLatestList<Row>(() => {
    const request = defer<{ list: Row[]; total: number }>();
    pending.push(request);

    return request.promise;
  });

  return { list, pending };
}

describe('createLatestList', () => {
  it('第 1 页的响应晚于第 2 页时，只展示第 2 页', async () => {
    const { list, pending } = createPagedList();

    const firstPage = list.reload();
    const secondPage = list.reload();

    // 第 2 页先回。
    take(pending, 1).resolve({ list: [{ id: 21 }], total: 21 });
    await secondPage;
    expect(list.rows.value).toEqual([{ id: 21 }]);
    expect(list.total.value).toBe(21);
    expect(list.loading.value).toBe(false);

    // 第 1 页迟到：数据和总数都不许被它改回去。
    take(pending, 0).resolve({ list: [{ id: 11 }], total: 11 });
    await firstPage;
    expect(list.rows.value).toEqual([{ id: 21 }]);
    expect(list.total.value).toBe(21);
  });

  it('先完成的旧请求不会提前关闭 loading', async () => {
    const { list, pending } = createPagedList();

    const firstPage = list.reload();
    const secondPage = list.reload();

    take(pending, 0).resolve({ list: [{ id: 11 }], total: 11 });
    await firstPage;
    expect(list.loading.value).toBe(true);

    take(pending, 1).resolve({ list: [{ id: 21 }], total: 21 });
    await secondPage;
    expect(list.loading.value).toBe(false);
  });

  it('最新一次请求失败时关闭 loading，且不破坏已有数据', async () => {
    const { list, pending } = createPagedList();

    const firstPage = list.reload();
    take(pending, 0).resolve({ list: [{ id: 11 }], total: 11 });
    await firstPage;

    const broken = list.reload();
    take(pending, 1).reject(new Error('查询失败'));
    await expect(broken).rejects.toThrow('查询失败');

    expect(list.loading.value).toBe(false);
    expect(list.rows.value).toEqual([{ id: 11 }]);
    expect(list.total.value).toBe(11);
  });
});
