import { resetAllStores, useAccessStore } from '@vben/stores';

const CHANNEL_NAME = 'base-admin:token-refresh';
const PEER_TIMEOUT = 100;
const VERSION_KEY = 'base-admin:session-version';

/**
 * 一次登录的身份标识。
 *
 * `sessionId` 就是访问令牌里的 `sid`：服务端每次登录生成新会话，刷新令牌
 * 轮换时沿用同一个 `sid`。所以它同时表达“哪个账号”和“哪一次登录”，正好
 * 用来判断一条广播该不该被采用。
 */
export interface SessionIdentity {
  sessionId: string;
  userId: string;
  version: number;
}

export interface SessionSnapshot extends SessionIdentity {
  accessToken: string;
  refreshToken: string;
}

export type SessionMessage =
  | { session: SessionSnapshot; type: 'login' }
  | { session: SessionSnapshot; type: 'session' }
  | { sessionId: string; type: 'logout' }
  | { sessionId: string; type: 'who' };

export type SessionDecision =
  | { kind: 'adopt' }
  | { kind: 'adopt-and-reload' }
  | { kind: 'ignore' }
  | { kind: 'logout' };

export interface SessionChannel {
  addEventListener(
    type: 'message',
    listener: (event: MessageEvent<SessionMessage>) => void,
  ): void;
  postMessage(message: SessionMessage): void;
  removeEventListener(
    type: 'message',
    listener: (event: MessageEvent<SessionMessage>) => void,
  ): void;
}

export interface SessionStorageLike {
  getItem(key: string): null | string;
  removeItem(key: string): void;
  setItem(key: string, value: string): void;
}

export interface SessionStoreLike {
  accessToken: null | string;
  refreshToken: null | string;
  setAccessToken(token: null | string): void;
  setRefreshToken(token: null | string): void;
}

/**
 * 从访问令牌里读出 `sid` 与 `uid`。
 *
 * 只解码不验签：验签是服务端的事，这里只回答“这枚令牌是谁的”，用来拦住
 * “把另一个账号的令牌塞进本页”这种情况。格式不对就当作没有会话。
 */
export function decodeAccessToken(
  accessToken: null | string,
): null | { sessionId: string; userId: string } {
  const payload = accessToken?.split('.')[1];
  if (!payload) {
    return null;
  }
  try {
    const normalized = payload.replaceAll('-', '+').replaceAll('_', '/');
    const remainder = normalized.length % 4;
    const padded =
      remainder === 0 ? normalized : normalized.padEnd(normalized.length + 4 - remainder, '=');
    const claims = JSON.parse(atob(padded)) as { sid?: unknown; uid?: unknown };
    if (typeof claims?.sid !== 'string' || claims.sid === '') {
      return null;
    }
    const userId =
      claims.uid === null || claims.uid === undefined ? '' : String(claims.uid);
    if (!userId) {
      return null;
    }
    return { sessionId: claims.sid, userId };
  } catch {
    return null;
  }
}

/**
 * 收到广播后该怎么办。
 *
 * 关键约束：没有登录态的标签页不接收令牌。否则用户点了“退出登录”之后，
 * 一封迟到的广播就能把令牌塞回来，页面不经过任何跳转又变成已登录。
 */
export function decideOnSessionMessage(
  current: null | SessionIdentity,
  message: SessionMessage,
): SessionDecision {
  if (message.type === 'who') {
    return { kind: 'ignore' };
  }
  if (message.type === 'logout') {
    return current?.sessionId === message.sessionId
      ? { kind: 'logout' }
      : { kind: 'ignore' };
  }
  if (!current) {
    return { kind: 'ignore' };
  }
  if (current.sessionId !== message.session.sessionId) {
    // 另一个标签页完成了新的登录（换账号，或同一账号重新登录）。
    // 就地换令牌会让本页的 userInfo、菜单和权限码停留在旧账号上，
    // 之后的写操作就会用新令牌、旧身份，审计也记错人。整页重载最干净。
    return { kind: 'adopt-and-reload' };
  }
  if (message.session.version <= current.version) {
    return { kind: 'ignore' };
  }
  return { kind: 'adopt' };
}

export interface SessionBusOptions {
  channel?: null | SessionChannel;
  getStore: () => null | SessionStoreLike;
  onLogout?: () => void;
  onReload?: () => void;
  peerTimeoutMs?: number;
  storage?: null | SessionStorageLike;
}

function resolveLocalStorage(): null | SessionStorageLike {
  try {
    return typeof localStorage === 'undefined' ? null : localStorage;
  } catch {
    return null;
  }
}

/**
 * 跨标签页的登录态交接。
 *
 * 同一浏览器里所有标签页共享 localStorage 里的令牌，但各自持有内存中的
 * Pinia 副本。只广播“令牌换了”是不够的：接收方无法判断这枚令牌属于哪个
 * 账号、属于哪一次登录，于是 A 账号的标签页会静默换成 B 账号的令牌，再用
 * B 的身份发请求。这里的协议给每条消息带上 userId、sessionId 和版本号，
 * 接收方先确认“这是我这次登录的更新版本”，再决定采用还是整页重载。
 */
export class SessionBus {
  private readonly channel: null | SessionChannel;
  private readonly getStore: () => null | SessionStoreLike;
  private readonly onLogout: () => void;
  private readonly onReload: () => void;
  private readonly peerTimeoutMs: number;
  private readonly storage: null | SessionStorageLike;
  /** 本页已知的版本号，按 sessionId 分开记；不与其他标签页共享。 */
  private readonly versions = new Map<string, number>();

  constructor(options: SessionBusOptions) {
    this.channel = options.channel ?? null;
    this.getStore = options.getStore;
    this.onLogout = options.onLogout ?? (() => {});
    this.onReload = options.onReload ?? (() => {});
    this.peerTimeoutMs = options.peerTimeoutMs ?? PEER_TIMEOUT;
    this.storage = options.storage ?? resolveLocalStorage();
    this.channel?.addEventListener('message', this.handleMessage);
  }

  /** 采用其他标签页交来的会话；只接受更新的版本。 */
  adopt(snapshot: SessionSnapshot) {
    const store = this.getStore();
    if (!store) {
      return;
    }
    store.setAccessToken(snapshot.accessToken);
    store.setRefreshToken(snapshot.refreshToken);
    if (snapshot.version > this.knownVersion(snapshot.sessionId)) {
      this.versions.set(snapshot.sessionId, snapshot.version);
      this.writeVersion(snapshot);
    }
  }

  /**
   * 询问其他标签页是否已经换过令牌；没有响应就认为本页应自行刷新。
   * 只接受属于本次登录的答复，别的账号的令牌一律不采用。
   */
  askPeer(): Promise<null | SessionSnapshot> {
    const channel = this.channel;
    const identity = this.currentIdentity();
    if (!channel || !identity) {
      return Promise.resolve(null);
    }
    const { sessionId } = identity;
    return new Promise((resolve) => {
      const finish = (session: null | SessionSnapshot) => {
        clearTimeout(timer);
        channel.removeEventListener('message', onMessage);
        resolve(session);
      };
      const onMessage = (event: MessageEvent<SessionMessage>) => {
        const message = event.data;
        if (
          message?.type === 'session' &&
          message.session.sessionId === sessionId &&
          message.session.refreshToken
        ) {
          finish(message.session);
        }
      };
      const timer = setTimeout(() => finish(null), this.peerTimeoutMs);
      channel.addEventListener('message', onMessage);
      channel.postMessage({ sessionId, type: 'who' });
    });
  }

  /** 当前标签页的会话身份；没有登录态时为 null。 */
  currentIdentity(): null | SessionIdentity {
    const decoded = decodeAccessToken(this.getStore()?.accessToken ?? null);
    if (!decoded) {
      return null;
    }
    return { ...decoded, version: this.knownVersion(decoded.sessionId) };
  }

  dispose() {
    this.channel?.removeEventListener('message', this.handleMessage);
  }

  /** 登录成功后调用：开启新的登录代次。 */
  publishLogin() {
    const snapshot = this.snapshot();
    if (!snapshot) {
      return;
    }
    const version = Math.max(
      Date.now(),
      this.knownVersion(snapshot.sessionId) + 1,
    );
    this.versions.set(snapshot.sessionId, version);
    this.writeVersion({ ...snapshot, version });
    this.channel?.postMessage({
      session: { ...snapshot, version },
      type: 'login',
    });
  }

  /** 登出（或凭据失效）后调用：让其他标签页一起下线。 */
  publishLogout() {
    const identity = this.currentIdentity();
    if (!identity) {
      return;
    }
    this.versions.delete(identity.sessionId);
    try {
      this.storage?.removeItem(VERSION_KEY);
    } catch {
      // 存储不可用不影响本页继续清理
    }
    this.channel?.postMessage({
      sessionId: identity.sessionId,
      type: 'logout',
    });
  }

  /** 刷新令牌轮换后调用：同一次登录内的版本递增。 */
  publishRotation() {
    const snapshot = this.snapshot();
    if (!snapshot) {
      return;
    }
    const version = this.knownVersion(snapshot.sessionId) + 1;
    this.versions.set(snapshot.sessionId, version);
    this.writeVersion({ ...snapshot, version });
    this.channel?.postMessage({
      session: { ...snapshot, version },
      type: 'session',
    });
  }

  /** 当前标签页可交接的完整会话（访问令牌 + 刷新令牌）。 */
  snapshot(): null | SessionSnapshot {
    const store = this.getStore();
    const identity = this.currentIdentity();
    if (!store?.accessToken || !store.refreshToken || !identity) {
      return null;
    }
    return {
      ...identity,
      accessToken: store.accessToken,
      refreshToken: store.refreshToken,
    };
  }

  private readonly handleMessage = (event: MessageEvent<SessionMessage>) => {
    const message = event.data;
    if (!message || typeof message !== 'object' || !('type' in message)) {
      return;
    }

    if (message.type === 'who') {
      const snapshot = this.snapshot();
      if (snapshot && snapshot.sessionId === message.sessionId) {
        this.channel?.postMessage({ session: snapshot, type: 'session' });
      }
      return;
    }

    const decision = decideOnSessionMessage(
      this.currentIdentity(),
      message,
    );
    if (decision.kind === 'ignore') {
      return;
    }
    if (decision.kind === 'logout') {
      this.onLogout();
      return;
    }
    if (message.type !== 'login' && message.type !== 'session') {
      return;
    }
    this.adopt(message.session);
    if (decision.kind === 'adopt-and-reload') {
      this.onReload();
    }
  };

  private knownVersion(sessionId: string): number {
    const known = this.versions.get(sessionId);
    if (known !== undefined) {
      return known;
    }
    const stored = this.readVersion(sessionId);
    this.versions.set(sessionId, stored);
    return stored;
  }

  private readVersion(sessionId: string): number {
    try {
      const raw = this.storage?.getItem(VERSION_KEY);
      if (!raw) {
        return 0;
      }
      const parsed = JSON.parse(raw) as {
        sessionId?: unknown;
        version?: unknown;
      };
      if (parsed?.sessionId !== sessionId) {
        return 0;
      }
      return typeof parsed.version === 'number' &&
        Number.isFinite(parsed.version)
        ? parsed.version
        : 0;
    } catch {
      return 0;
    }
  }

  private writeVersion(identity: SessionIdentity) {
    try {
      this.storage?.setItem(
        VERSION_KEY,
        JSON.stringify({
          sessionId: identity.sessionId,
          version: identity.version,
        }),
      );
    } catch {
      // 存储不可用时只影响重载后的版本排序，不影响本页行为
    }
  }
}

let sessionBus: null | SessionBus = null;

/**
 * 全局单例。消息通道与 store 都在首次使用时才解析，避免模块加载期就
 * 依赖 Pinia 是否已经安装。
 */
export function getSessionBus(): SessionBus {
  sessionBus ??= new SessionBus({
    channel:
      typeof BroadcastChannel === 'undefined'
        ? null
        : new BroadcastChannel(CHANNEL_NAME),
    getStore: () => {
      try {
        return useAccessStore();
      } catch {
        return null;
      }
    },
    onLogout: () => {
      // 同一个会话在别处被注销（改密码、管理员踢下线），本页也必须下线：
      // 先清干净内存与持久化，再整页重载让路由守卫送去登录页。
      resetAllStores();
      window.location.reload();
    },
    onReload: () => window.location.reload(),
  });
  return sessionBus;
}
