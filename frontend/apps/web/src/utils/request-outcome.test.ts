import { describe, expect, it } from 'vitest';

import { isOutcomeUnknown } from './request-outcome';

describe('isOutcomeUnknown', () => {
  it('服务端报告处理超时（50400）视为结果未知', () => {
    expect(isOutcomeUnknown({ code: 50_400, message: '请求处理超时' })).toBe(true);
    expect(
      isOutcomeUnknown({
        code: 'ERR_BAD_RESPONSE',
        response: { data: { code: 50_400 }, status: 504 },
      }),
    ).toBe(true);
  });

  it('没有任何响应的超时与断网视为结果未知', () => {
    expect(isOutcomeUnknown({ code: 'ECONNABORTED' })).toBe(true);
    expect(isOutcomeUnknown({ code: 'ERR_NETWORK' })).toBe(true);
    expect(isOutcomeUnknown({ code: 'ERR_CONNECTION_RESET' })).toBe(true);
  });

  it('网关 502/504 视为结果未知', () => {
    expect(isOutcomeUnknown({ response: { status: 502 } })).toBe(true);
    expect(isOutcomeUnknown({ response: { status: 504 } })).toBe(true);
  });

  it('拿到了服务端结论的错误不算未知', () => {
    // 明确的 4xx：重名、参数错误、无权限
    expect(
      isOutcomeUnknown({ code: 'ERR_BAD_REQUEST', response: { status: 409 } }),
    ).toBe(false);
    // 明确的 5xx：axios 会给出 ERR_BAD_RESPONSE，但响应已经回来了
    expect(
      isOutcomeUnknown({ code: 'ERR_BAD_RESPONSE', response: { status: 500 } }),
    ).toBe(false);
    // 业务错误码
    expect(isOutcomeUnknown({ code: 40_901, message: '用户名已存在' })).toBe(false);
  });

  it('非对象输入不算未知', () => {
    expect(isOutcomeUnknown(undefined)).toBe(false);
    expect(isOutcomeUnknown(null)).toBe(false);
    expect(isOutcomeUnknown('timeout')).toBe(false);
  });
});
