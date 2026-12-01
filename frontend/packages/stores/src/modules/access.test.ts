import { describe, expect, it } from 'vitest';

import { ACCESS_PERSISTED_KEYS } from './access';

describe('ACCESS_PERSISTED_KEYS', () => {
  it('不持久化权限码：撤权必须在下一次请求时反映到界面上', () => {
    expect([...ACCESS_PERSISTED_KEYS]).not.toContain('accessCodes');
  });

  it('持久化令牌与锁屏状态，刷新后无需重新登录', () => {
    expect([...ACCESS_PERSISTED_KEYS]).toEqual(
      expect.arrayContaining([
        'accessToken',
        'isLockScreen',
        'lockScreenPassword',
        'refreshToken',
      ]),
    );
  });
});
