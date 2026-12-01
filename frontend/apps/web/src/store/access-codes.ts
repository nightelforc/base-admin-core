import { useAccessStore } from '@vben/stores';

import { getAccessCodesApi } from '#/api';
import { createThrottledRefresh } from '#/utils/throttled-refresh';

/**
 * 权限被拒后重新取一次权限码。
 *
 * 权限码反映的是服务端此刻的授权：管理员撤销某个权限后，页面仍按旧集合
 * 渲染按钮，直到下一次请求被拒。这里在 403 之后补一次取码（节流五秒），
 * 让撤销在下一次点击时就体现在界面上；真正的判据始终在后端。
 */
export const refreshAccessCodes = createThrottledRefresh(async () => {
  const accessCodes = await getAccessCodesApi();
  useAccessStore().setAccessCodes(accessCodes);
});
