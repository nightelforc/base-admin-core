/**
 * 判断一次失败的请求是否属于“结果未知”。
 *
 * 前端的等待上限比后端的处理预算大，正常情况下服务端总能先给出结论
 * （成功，或者 `50400` 请求处理超时）。但在两种边缘情况下，服务端是否
 * 已经落库无人能保证：
 *
 * 1. 连接在响应回来之前断掉：超时、断网、代理 502/504——请求可能已经
 *    到达服务端并提交，只是响应没回来；
 * 2. 服务端自己报告 `50400`：处理器放弃了，但事务是否已经提交取决于
 *    它有没有在提交前检查 context。
 *
 * 这些情况不能当成“失败”让用户直接重试——重试可能产生重复数据，或者
 * 把别人的修改再覆盖一次。调用方应当先对账（重新查询），再决定下一步。
 */

/** 服务端在处理器超时后返回的业务码（`apperr.CodeRequestTimeout`）。 */
const SERVER_TIMEOUT_CODE = 50_400;

/** 网关类状态码：请求可能已经送达服务端，只是响应没回来。 */
const GATEWAY_STATUSES = new Set([502, 504]);

/** axios 在“没收到响应”时给出的错误码前缀。 */
const NETWORK_ERROR_PREFIX = 'ERR_';

/** 超时错误码：axios 在请求超时后给出。 */
const TIMEOUT_ERROR_CODES = new Set(['ECONNABORTED', 'ETIMEDOUT']);

/** 提示文案：用于告诉用户“结果未知”，而不是“失败”。 */
export const OUTCOME_UNKNOWN_MESSAGE =
  '网络异常或超时，结果可能已生效，请刷新确认';

interface MaybeAxiosError {
  code?: unknown;
  response?: {
    data?: { code?: unknown };
    status?: number;
  };
  status?: unknown;
}

/**
 * 判断错误是否意味着“服务端可能已经处理，但我们没拿到结论”。
 * @param error 请求抛出的错误：可能是 axios 错误，也可能是响应体
 */
export function isOutcomeUnknown(error: unknown): boolean {
  if (!error || typeof error !== 'object') {
    return false;
  }

  const { code, response, status } = error as MaybeAxiosError;
  const codeText = typeof code === 'string' ? code : '';
  const httpStatus =
    typeof status === 'number' ? status : response?.status;

  // 服务端明确表示处理超时：结论是“可能在提交之后才放弃”，仍按未知处理。
  const businessCode =
    response?.data?.code ?? (typeof code === 'number' ? code : undefined);
  if (businessCode === SERVER_TIMEOUT_CODE) {
    return true;
  }

  if (httpStatus !== undefined && GATEWAY_STATUSES.has(httpStatus)) {
    return true;
  }

  // 没有任何响应（超时、断网、连接被重置）：无法确定服务端看到没有。
  // 有响应时 axios 也会给 `ERR_BAD_REQUEST` / `ERR_BAD_RESPONSE`，
  // 那是明确的 4xx/5xx，不算未知。
  if (!response) {
    return TIMEOUT_ERROR_CODES.has(codeText) || codeText.startsWith(NETWORK_ERROR_PREFIX);
  }

  return false;
}
