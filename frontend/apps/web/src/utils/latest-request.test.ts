import { describe, expect, it } from 'vitest';

import { createLatestRequest } from './latest-request';

interface Menu {
  id: number;
}

interface AssignState {
  menuIds: number[];
  open: boolean;
  target: null | string;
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

function take<T>(map: Map<string, T>, key: string): T {
  const value = map.get(key);
  if (value === undefined) {
    throw new Error(`没有找到 ${key} 的在途请求`);
  }

  return value;
}

/**
 * 与 `views/system/role/index.vue` 的 `openAssignMenus` 同构：
 * 目标、树、勾选项只在「本次仍是最新请求」的分支里一起写入。
 */
function createDrawer(fetch: (target: string) => Promise<{ menus: Menu[] }>) {
  const requests = createLatestRequest();
  const state: AssignState = { menuIds: [], open: false, target: null };

  async function open(target: string) {
    const isLatest = requests.begin();
    try {
      const { menus } = await fetch(target);
      if (!isLatest()) {
        return;
      }
      state.open = true;
      state.target = target;
      state.menuIds = menus.map((menu) => menu.id);
    } catch {
      // 与组件一致：失败时不写入任何状态。
    }
  }

  return { open, requests, state };
}

describe('createLatestRequest', () => {
  it('只有最后发起的请求算最新', () => {
    const requests = createLatestRequest();

    const first = requests.begin();
    const second = requests.begin();

    expect(first()).toBe(false);
    expect(second()).toBe(true);
  });

  it('reset 之后所有在途请求都作废', () => {
    const requests = createLatestRequest();

    const inFlight = requests.begin();
    requests.reset();

    expect(inFlight()).toBe(false);
  });
});

describe('授权抽屉的乱序响应（FE-03）', () => {
  it('先点的角色后返回时，不会把它写成后点的角色的授权', async () => {
    const pending = new Map<string, Deferred<{ menus: Menu[] }>>();
    const drawer = createDrawer((target) => {
      const request = defer<{ menus: Menu[] }>();
      pending.set(target, request);

      return request.promise;
    });

    const roleA = drawer.open('A');
    const roleB = drawer.open('B');

    // B 先回：抽屉打开的是 B。
    take(pending, 'B').resolve({ menus: [{ id: 201 }, { id: 202 }] });
    await roleB;
    expect(drawer.state).toEqual({
      menuIds: [201, 202],
      open: true,
      target: 'B',
    });

    // A 迟到：标题是 B，因此 A 的树与勾选项一个都不能落进来。
    take(pending, 'A').resolve({ menus: [{ id: 101 }] });
    await roleA;
    expect(drawer.state).toEqual({
      menuIds: [201, 202],
      open: true,
      target: 'B',
    });
  });

  it('后点的角色失败时，先点的迟到成功也不会打开抽屉', async () => {
    const pending = new Map<string, Deferred<{ menus: Menu[] }>>();
    const drawer = createDrawer((target) => {
      const request = defer<{ menus: Menu[] }>();
      pending.set(target, request);

      return request.promise;
    });

    const roleA = drawer.open('A');
    const roleB = drawer.open('B');

    take(pending, 'B').reject(new Error('B 加载失败'));
    await roleB;
    expect(drawer.state).toEqual({ menuIds: [], open: false, target: null });

    take(pending, 'A').resolve({ menus: [{ id: 101 }] });
    await roleA;
    expect(drawer.state).toEqual({ menuIds: [], open: false, target: null });
  });
});
