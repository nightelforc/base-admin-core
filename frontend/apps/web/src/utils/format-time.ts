import { useTimezoneStore } from '@vben/stores';

/**
 * 兜底时区：时区 store 里没有值时按东八区展示。
 */
export const DISPLAY_TIMEZONE = 'Asia/Shanghai';

/** 按目标时区格式化的缓存，避免每次都重建 Intl 实例。 */
const formatters = new Map<string, Intl.DateTimeFormat>();

function getFormatter(timezone: string): Intl.DateTimeFormat {
  let formatter = formatters.get(timezone);
  if (!formatter) {
    formatter = new Intl.DateTimeFormat('en-US', {
      day: '2-digit',
      hour: '2-digit',
      hourCycle: 'h23',
      minute: '2-digit',
      month: '2-digit',
      second: '2-digit',
      timeZone: timezone,
      year: 'numeric',
    });
    formatters.set(timezone, formatter);
  }
  return formatter;
}

/**
 * 把接口返回的时间格式化成列表展示用的 `YYYY-MM-DD HH:mm:ss`。
 *
 * 空值、非法值一律返回 `-`。默认按顶栏与设置面板共用的时区 store 换算，
 * 用户切换时区后列表随之重新渲染；调用方也可显式传入其它时区。
 * @param value 接口返回的时间字符串
 * @param timezone 目标时区，默认取时区 store 里的当前时区
 */
export function formatTimeOrDash(
  value?: null | string,
  timezone?: string,
): string {
  if (!value) {
    return '-';
  }
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return '-';
  }
  const zone = timezone || useTimezoneStore().timezone || DISPLAY_TIMEZONE;
  const parts = getFormatter(zone).formatToParts(date);
  const lookup = (type: Intl.DateTimeFormatPartTypes) =>
    parts.find((part) => part.type === type)?.value ?? '';
  return `${lookup('year')}-${lookup('month')}-${lookup('day')} ${lookup(
    'hour',
  )}:${lookup('minute')}:${lookup('second')}`;
}
