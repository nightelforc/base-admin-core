import type { DialogOptions } from 'naive-ui';

import { describe, expect, it, vi } from 'vitest';

import { createConfirmAction } from './confirm';

interface DialogDouble {
  calls: DialogOptions[];
  error: (options: DialogOptions) => unknown;
}

function createDialogDouble(): DialogDouble {
  const calls: DialogOptions[] = [];
  const error = vi.fn((options: DialogOptions) => {
    calls.push(options);
    return {};
  });
  return { calls, error };
}

const CONFIRM_OPTIONS = {
  cancelText: '取消',
  confirmText: '删除',
  content: '删除用户「zhangsan」后该账号会立即下线，且无法恢复。',
  title: '删除用户',
};

describe('createConfirmAction', () => {
  it('把选项映射成 Naive dialog 的配置，并关掉遮罩/ESC/关闭按钮等出口', async () => {
    const dialog = createDialogDouble();
    const confirmAction = createConfirmAction(dialog);

    const pending = confirmAction(CONFIRM_OPTIONS);
    const options = dialog.calls[0]!;

    expect(dialog.error).toHaveBeenCalledTimes(1);
    expect(options).toMatchObject({
      closable: false,
      closeOnEsc: false,
      content: CONFIRM_OPTIONS.content,
      maskClosable: false,
      negativeText: '取消',
      positiveText: '删除',
      title: '删除用户',
      type: 'error',
    });
    // 只有「确认」能放行，重复点击也只结算一次
    options.onPositiveClick!(new MouseEvent('click'));
    options.onPositiveClick!(new MouseEvent('click'));

    await expect(pending).resolves.toBe(true);
    expect(dialog.error).toHaveBeenCalledTimes(1);
  });

  it('点取消返回 false', async () => {
    const dialog = createDialogDouble();
    const confirmAction = createConfirmAction(dialog);

    const pending = confirmAction(CONFIRM_OPTIONS);
    dialog.calls[0]!.onNegativeClick!(new MouseEvent('click'));

    await expect(pending).resolves.toBe(false);
  });

  it('被关闭（onClose）返回 false', async () => {
    const dialog = createDialogDouble();
    const confirmAction = createConfirmAction(dialog);

    const pending = confirmAction(CONFIRM_OPTIONS);
    dialog.calls[0]!.onClose!();

    await expect(pending).resolves.toBe(false);
  });

  it('取消不发请求，确认只发一次（双击也不重复）', async () => {
    const dialog = createDialogDouble();
    const confirmAction = createConfirmAction(dialog);
    const deleteApi = vi.fn(async () => {});

    // 页面里的写法：只有确认之后才发请求
    async function handleDelete() {
      const confirmed = await confirmAction(CONFIRM_OPTIONS);
      if (!confirmed) {
        return;
      }
      await deleteApi();
    }

    const cancelled = handleDelete();
    dialog.calls[0]!.onNegativeClick!(new MouseEvent('click'));
    await cancelled;
    expect(deleteApi).not.toHaveBeenCalled();

    const confirmed = handleDelete();
    const onPositiveClick = dialog.calls[1]!.onPositiveClick!;
    onPositiveClick(new MouseEvent('click'));
    onPositiveClick(new MouseEvent('click'));
    await confirmed;

    expect(deleteApi).toHaveBeenCalledTimes(1);
  });
});
