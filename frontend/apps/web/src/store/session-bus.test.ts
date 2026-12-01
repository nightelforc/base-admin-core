import type { SessionMessage, SessionStoreLike } from './session-bus';

import { describe, expect, it } from 'vitest';

import { decodeAccessToken, SessionBus } from './session-bus';

type Listener = (event: MessageEvent<SessionMessage>) => void;

interface FakeChannel {
  addEventListener: (type: 'message', listener: Listener) => void;
  dispatch: (data: SessionMessage) => void;
  postMessage: (data: SessionMessage) => void;
  removeEventListener: (type: 'message', listener: Listener) => void;
}

/** 模拟 BroadcastChannel：投递是异步的，且只发给其他标签页。 */
function createHub() {
  const members = new Set<FakeChannel>();
  const pending: Array<() => void> = [];
  let seq = 0;

  function createChannel(): FakeChannel {
    const id = ++seq;
    const listeners = new Set<Listener>();
    const channel: FakeChannel & { id: number } = {
      addEventListener: (_type: 'message', listener: Listener) => {
        listeners.add(listener);
      },
      dispatch(data: SessionMessage) {
        for (const listener of listeners) {
          listener({ data } as MessageEvent<SessionMessage>);
        }
      },
      id,
      postMessage: (data: SessionMessage) => {
        for (const member of members) {
          if ((member as FakeChannel & { id: number }).id === id) {
            continue;
          }
          pending.push(() => member.dispatch(structuredClone(data)));
        }
      },
      removeEventListener: (_type: 'message', listener: Listener) => {
        listeners.delete(listener);
      },
    };
    members.add(channel);
    return channel;
  }

  async function flush() {
    while (pending.length > 0) {
      const job = pending.shift()!;
      job();
      await Promise.resolve();
    }
  }

  return { createChannel, flush };
}

function createStorage() {
  const data = new Map<string, string>();
  return {
    getItem: (key: string) => data.get(key) ?? null,
    removeItem: (key: string) => {
      data.delete(key);
    },
    setItem: (key: string, value: string) => {
      data.set(key, value);
    },
  };
}

/** 生成一枚带 sid/uid 的假 JWT；签名段只是标签，用来区分不同代次。 */
function makeToken(sessionId: string, userId: number, tag: string) {
  const header = btoa('{"alg":"none","typ":"JWT"}');
  const payload = btoa(JSON.stringify({ sid: sessionId, uid: userId }))
    .replaceAll('+', '-')
    .replaceAll('/', '_')
    .replaceAll('=', '');
  return `${header}.${payload}.${tag}`;
}

function createStore(session: {
  accessToken: null | string;
  refreshToken: null | string;
}): SessionStoreLike {
  return {
    accessToken: session.accessToken,
    refreshToken: session.refreshToken,
    setAccessToken(token: null | string) {
      this.accessToken = token;
    },
    setRefreshToken(token: null | string) {
      this.refreshToken = token;
    },
  };
}

interface TabOptions {
  sessionId: string;
  tag: string;
  userId: number;
}

function createTab(
  hub: ReturnType<typeof createHub>,
  storage: ReturnType<typeof createStorage>,
  options: TabOptions,
) {
  const { sessionId, tag, userId } = options;
  const store = createStore({
    accessToken: makeToken(sessionId, userId, tag),
    refreshToken: `refresh-${tag}`,
  });
  const reloads: string[] = [];
  const logouts: string[] = [];
  const bus = new SessionBus({
    channel: hub.createChannel(),
    getStore: () => store,
    onLogout: () => logouts.push(tag),
    onReload: () => reloads.push(tag),
    peerTimeoutMs: 20,
    storage,
  });
  return { bus, logouts, reloads, store };
}

describe('decodeAccessToken', () => {
  it('读出 sid 与 uid', () => {
    expect(decodeAccessToken(makeToken('sid-1', 7, 'x'))).toEqual({
      sessionId: 'sid-1',
      userId: '7',
    });
  });

  it('格式不对或缺少声明时当作没有会话', () => {
    expect(decodeAccessToken(null)).toBeNull();
    expect(decodeAccessToken('not-a-jwt')).toBeNull();
    expect(decodeAccessToken('a.b.c')).toBeNull();
  });
});

describe('session bus', () => {
  it('同一次登录的刷新只换令牌，不重载', async () => {
    const hub = createHub();
    const storage = createStorage();
    const a = createTab(hub, storage, { sessionId: 'sid-a', tag: 'a1', userId: 1 });
    const b = createTab(hub, storage, { sessionId: 'sid-a', tag: 'a1', userId: 1 });

    a.bus.publishLogin();
    await hub.flush();
    expect(a.bus.currentIdentity()?.version).toBeGreaterThan(0);
    expect(b.store.accessToken).toBe(makeToken('sid-a', 1, 'a1'));

    a.store.accessToken = makeToken('sid-a', 1, 'a2');
    a.store.refreshToken = 'refresh-a2';
    a.bus.publishRotation();
    await hub.flush();

    expect(b.store.accessToken).toBe(makeToken('sid-a', 1, 'a2'));
    expect(b.store.refreshToken).toBe('refresh-a2');
    expect(b.reloads).toHaveLength(0);
    expect(b.logouts).toHaveLength(0);
  });

  it('另一个标签页换了账号时整页重载，而不是就地换令牌', async () => {
    const hub = createHub();
    const storage = createStorage();
    const a = createTab(hub, storage, { sessionId: 'sid-a', tag: 'a1', userId: 1 });

    a.bus.publishLogin();
    await hub.flush();
    expect(a.reloads).toHaveLength(0);

    // 用户在另一个标签页登录了另一个账号
    const settings = createTab(hub, storage, {
      sessionId: 'sid-b',
      tag: 'b1',
      userId: 2,
    });
    settings.bus.publishLogin();
    await hub.flush();

    expect(a.store.accessToken).toBe(makeToken('sid-b', 2, 'b1'));
    expect(a.reloads).toHaveLength(1);

    // 重载后本页已是 B 的会话，后续轮换恢复成就地更新
    settings.store.accessToken = makeToken('sid-b', 2, 'b2');
    settings.bus.publishRotation();
    await hub.flush();
    expect(a.store.accessToken).toBe(makeToken('sid-b', 2, 'b2'));
    expect(a.reloads).toHaveLength(1);
  });

  it('已登出的标签页不会被迟到的广播重新唤醒', async () => {
    const hub = createHub();
    const storage = createStorage();
    const a = createTab(hub, storage, { sessionId: 'sid-a', tag: 'a1', userId: 1 });
    const b = createTab(hub, storage, { sessionId: 'sid-a', tag: 'a1', userId: 1 });

    b.store.accessToken = null;
    b.store.refreshToken = null;

    a.bus.publishRotation();
    await hub.flush();

    expect(b.store.accessToken).toBeNull();
    expect(b.store.refreshToken).toBeNull();
  });

  it('同一个会话被注销时其他标签页一起下线，别的会话不受影响', async () => {
    const hub = createHub();
    const storage = createStorage();
    const a = createTab(hub, storage, { sessionId: 'sid-a', tag: 'a1', userId: 1 });

    a.bus.publishLogin();
    await hub.flush();

    const b = createTab(hub, storage, { sessionId: 'sid-a', tag: 'a1', userId: 1 });
    const other = createTab(hub, storage, {
      sessionId: 'sid-b',
      tag: 'b1',
      userId: 2,
    });

    a.bus.publishLogout();
    await hub.flush();

    expect(b.logouts).toHaveLength(1);
    expect(other.logouts).toHaveLength(0);
  });

  it('只接受属于本次登录的对端令牌', async () => {
    const hub = createHub();
    const storage = createStorage();
    const a = createTab(hub, storage, { sessionId: 'sid-a', tag: 'a1', userId: 1 });
    const other = createTab(hub, storage, {
      sessionId: 'sid-b',
      tag: 'b1',
      userId: 2,
    });

    const alone = a.bus.askPeer();
    await hub.flush();
    expect(await alone).toBeNull();

    const b = createTab(hub, storage, { sessionId: 'sid-a', tag: 'a1', userId: 1 });
    const answered = a.bus.askPeer();
    await hub.flush();
    const peer = await answered;

    expect(peer?.refreshToken).toBe('refresh-a1');
    expect(b.bus.snapshot()?.refreshToken).toBe('refresh-a1');
    // 别的账号的会话出现在本页时同样走重载，不会静默变成另一个身份
    expect(other.reloads).toHaveLength(1);
  });

  it('版本没有前进的广播会被忽略', async () => {
    const hub = createHub();
    const storage = createStorage();
    const a = createTab(hub, storage, { sessionId: 'sid-a', tag: 'a1', userId: 1 });
    const b = createTab(hub, storage, { sessionId: 'sid-a', tag: 'a1', userId: 1 });

    b.bus.publishLogin();
    await hub.flush();
    const stableToken = a.store.accessToken;

    // 迟到的旧版本广播（例如某个标签页轮换顺序错乱）
    const forged: SessionMessage = {
      session: {
        accessToken: makeToken('sid-a', 1, 'stale'),
        refreshToken: 'refresh-stale',
        sessionId: 'sid-a',
        userId: '1',
        version: 0,
      },
      type: 'session',
    };
    hub.createChannel().postMessage(forged);
    await hub.flush();

    expect(a.store.accessToken).toBe(stableToken);
    expect(a.store.refreshToken).toBe('refresh-a1');
  });
});
