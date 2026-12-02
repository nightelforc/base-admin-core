import { createConfirmAction } from '#/utils/confirm';

import { dialog } from './naive';

/**
 * 危险操作确认框。用 Naive UI 的 dialog，与页面里其余组件共用
 * `NConfigProvider` 注入的设计令牌（主题色、圆角、遮罩色随之切换）。
 */
export const confirmAction = createConfirmAction(dialog);
