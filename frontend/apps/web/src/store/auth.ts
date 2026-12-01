import type { Recordable, UserInfo } from '@vben/types';

import { ref } from 'vue';
import { useRouter } from 'vue-router';

import { LOGIN_PATH } from '@vben/constants';
import { resetAllStores, useAccessStore, useUserStore } from '@vben/stores';

import { defineStore } from 'pinia';

import { notification } from '#/adapter/naive';
import { getAccessCodesApi, getUserInfoApi, loginApi, logoutApi } from '#/api';
import { $t } from '#/locales';
import { NO_MENU_PATH } from '#/router/routes';
import { getSessionBus } from '#/store/session-bus';

export const useAuthStore = defineStore('auth', () => {
  const accessStore = useAccessStore();
  const userStore = useUserStore();
  const router = useRouter();

  const loginLoading = ref(false);

  /**
   * 异步处理登录操作
   * @param params 登录表单数据
   */
  async function authLogin(
    params: Recordable<any>,
    onSuccess?: () => Promise<void> | void,
  ) {
    // 异步处理用户登录操作并获取 accessToken
    let userInfo: null | UserInfo = null;
    try {
      loginLoading.value = true;
      const { accessToken, refreshToken } = await loginApi(params);

      // 如果成功获取到 accessToken
      if (accessToken) {
        // 将 accessToken 存储到 accessStore 中
        accessStore.setAccessToken(accessToken);
        // 同时保存 refreshToken，用于访问令牌过期后的静默续期
        accessStore.setRefreshToken(refreshToken ?? null);
        // 开启新的登录代次：其他标签页据此判断“共享存储换了主人”，
        // 整页重载成新账号，而不是继续用旧账号的身份发请求
        getSessionBus().publishLogin();

        // 获取用户信息并存储到 accessStore 中
        const [fetchUserInfoResult, accessCodes] = await Promise.all([
          fetchUserInfo(),
          getAccessCodesApi(),
        ]);

        userInfo = fetchUserInfoResult;

        userStore.setUserInfo(userInfo);
        accessStore.setAccessCodes(accessCodes);

        if (accessStore.loginExpired) {
          accessStore.setLoginExpired(false);
        } else {
          onSuccess
            ? await onSuccess?.()
            : await router.push(userInfo.homePath || NO_MENU_PATH);
        }

        if (userInfo?.realName) {
          notification.success({
            content: $t('authentication.loginSuccess'),
            description: `${$t('authentication.loginSuccessDesc')}:${userInfo?.realName}`,
            duration: 3000,
          });
        }
      }
    } finally {
      loginLoading.value = false;
    }

    return {
      userInfo,
    };
  }

  /**
   * 仅清理本地登录态并回到登录页，不调用后端注销接口。
   * 适用于服务端会话已经失效的场景，例如修改密码后后端会注销全部会话。
   * @param redirect 是否在登录页 query 中携带当前地址
   */
  async function logoutLocal(redirect: boolean = true) {
    // 先广播再清状态：同一个会话的其他标签页已经没有继续存在的理由，
    // 让它们一起回到登录页，而不是各刷各的、各自撞一次 401。
    getSessionBus().publishLogout();
    resetAllStores();
    accessStore.setLoginExpired(false);

    // 回登录页带上当前路由地址
    await router.replace({
      path: LOGIN_PATH,
      query: redirect
        ? {
            redirect: encodeURIComponent(router.currentRoute.value.fullPath),
          }
        : {},
    });
  }

  /**
   * 退出登录
   * @param redirect 是否在登录页 query 中携带当前地址
   */
  async function logout(redirect: boolean = true) {
    try {
      // 显式传入当前令牌：登出接口不依赖全局登录态是否已被清理
      await logoutApi(accessStore.accessToken);
    } catch {
      // 会话可能已经失效，后端返回 401 属于预期，忽略即可
    }
    await logoutLocal(redirect);
  }

  async function fetchUserInfo() {
    const userInfo = await getUserInfoApi();
    userStore.setUserInfo(userInfo);
    return userInfo;
  }

  function $reset() {
    loginLoading.value = false;
  }

  return {
    $reset,
    authLogin,
    fetchUserInfo,
    loginLoading,
    logout,
    logoutLocal,
  };
});
