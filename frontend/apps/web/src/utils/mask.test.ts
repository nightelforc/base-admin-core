import { describe, expect, it } from 'vitest';

import { maskEmail, maskPhone } from './mask';

describe('maskPhone', () => {
  it('保留前 3 位与后 4 位', () => {
    expect(maskPhone('13800008293')).toBe('138****8293');
  });

  it('过短的号码原样返回', () => {
    expect(maskPhone('12345')).toBe('12345');
  });

  it('去空白后为空则返回空串', () => {
    expect(maskPhone('   ')).toBe('');
  });
});

describe('maskEmail', () => {
  it('本地部只保留首字符', () => {
    expect(maskEmail('ant@sign.com')).toBe('a***@sign.com');
  });

  it('没有 @ 或本地部为空时原样返回', () => {
    expect(maskEmail('not-an-email')).toBe('not-an-email');
    expect(maskEmail('@sign.com')).toBe('@sign.com');
  });

  it('去空白后为空则返回空串', () => {
    expect(maskEmail('')).toBe('');
  });
});
