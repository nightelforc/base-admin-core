import type { DialogOptions } from 'naive-ui';

/**
 * 危险操作的二次确认。
 *
 * 工厂形态让调用方注入 Naive UI 的 dialog，本文件因此不依赖应用上下文
 * （`#/*` 别名、`NMessageProvider` 等），可以在纯单测环境里运行。
 */

export interface ConfirmOptions {
  /** 取消按钮文案 */
  cancelText: string;
  /** 确认按钮文案 */
  confirmText: string;
  /** 正文：说清「动的是谁」和「动完会怎样」 */
  content: string;
  title: string;
  /** 弹窗类型，默认 error（红色图标与红色确认按钮） */
  type?: 'error' | 'warning';
}

export type ConfirmAction = (options: ConfirmOptions) => Promise<boolean>;

interface DialogLike {
  error: (options: DialogOptions) => unknown;
}

/**
 * 弹出只有「取消 / 确认」两个出口的确认框：遮罩、ESC、右上角关闭都被关掉，
 * 点遮罩不会误关。
 *
 * 确认返回 true，取消返回 false；不会 reject。
 */
export function createConfirmAction(dialog: DialogLike): ConfirmAction {
  return (options) =>
    new Promise<boolean>((resolve) => {
      let settled = false;
      const settle = (confirmed: boolean) => {
        if (settled) {
          return;
        }
        settled = true;
        resolve(confirmed);
      };

      dialog.error({
        autoFocus: true,
        closable: false,
        closeOnEsc: false,
        content: options.content,
        maskClosable: false,
        negativeText: options.cancelText,
        onClose: () => settle(false),
        onNegativeClick: () => settle(false),
        onPositiveClick: () => settle(true),
        positiveText: options.confirmText,
        title: options.title,
        type: options.type ?? 'error',
      });
    });
}
