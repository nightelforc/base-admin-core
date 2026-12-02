/**
 * 个人中心展示用的脱敏工具
 *
 * 安全设置页只需要“是否绑定”和“绑定的是什么（脱敏）”，
 * 展示完整手机号、邮箱会把敏感信息暴露给肩窥者。
 */

/** 手机号脱敏：保留前 3 位与后 4 位，过短的号码原样返回 */
export function maskPhone(phone: string): string {
  const value = phone.trim();
  if (value.length < 7) {
    return value;
  }
  return `${value.slice(0, 3)}****${value.slice(-4)}`;
}

/** 邮箱脱敏：本地部只保留首字符，域名原样保留 */
export function maskEmail(email: string): string {
  const value = email.trim();
  const atIndex = value.indexOf('@');
  if (atIndex <= 0 || atIndex === value.length - 1) {
    return value;
  }
  return `${value.slice(0, 1)}***${value.slice(atIndex)}`;
}
