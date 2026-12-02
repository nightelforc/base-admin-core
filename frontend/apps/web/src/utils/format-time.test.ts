import { useTimezoneStore } from '@vben/stores';

import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it } from 'vitest';

import { DISPLAY_TIMEZONE, formatTimeOrDash } from './format-time';

let timezoneStore: ReturnType<typeof useTimezoneStore>;

beforeEach(() => {
  setActivePinia(createPinia());
  timezoneStore = useTimezoneStore();
});

describe('formatTimeOrDash', () => {
  it('按时区 store 的当前时区换算', async () => {
    await timezoneStore.setTimezone('America/New_York');
    expect(formatTimeOrDash('2026-12-01T09:53:23Z')).toBe(
      '2026-12-01 04:53:23',
    );
    await timezoneStore.setTimezone(DISPLAY_TIMEZONE);
    expect(formatTimeOrDash('2026-12-01T09:53:23Z')).toBe(
      '2026-12-01 17:53:23',
    );
  });

  it('本地时区与 UTC 的日期不同时按本地日期展示', async () => {
    await timezoneStore.setTimezone('America/New_York');
    expect(formatTimeOrDash('2026-12-01T01:00:00Z')).toBe(
      '2026-11-30 20:00:00',
    );
  });

  it('显式传入的时区优先于 store', async () => {
    await timezoneStore.setTimezone('America/New_York');
    expect(formatTimeOrDash('2026-12-01T09:53:23Z', 'Asia/Tokyo')).toBe(
      '2026-12-01 18:53:23',
    );
  });

  it('空值与非法值返回 -', async () => {
    expect(formatTimeOrDash(null)).toBe('-');
    expect(formatTimeOrDash()).toBe('-');
    expect(formatTimeOrDash('not-a-date')).toBe('-');
  });
});
