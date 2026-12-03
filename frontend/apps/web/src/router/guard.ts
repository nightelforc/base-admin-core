import type { RouteLocationNormalized, Router } from 'vue-router';

import type { BasicUserInfo } from '@vben/types';

import { LOGIN_PATH } from '@vben/constants';
import { preferences } from '@vben/preferences';
import { useAccessStore, useUserStore } from '@vben/stores';
import { startProgress, stopProgress } from '@vben/utils';

import { getAccessCodesApi } from '#/api';
import { accessRoutes, coreRouteNames, NO_MENU_PATH } from '#/router/routes';
import { useAuthStore } from '#/store';

import { generateAccess } from './access';

/**
 * 通用守卫配置
 * @param router
 */
function setupCommonGuard(router: Router) {
  // 记录已经加载的页面
  const loadedPaths = new Set<string>();

  router.beforeEach((to) => {
    to.meta.loaded = loadedPaths.has(to.path);

    // 页面加载进度条
    if (!to.meta.loaded && preferences.transition.progress) {
      startProgress();
    }
    return true;
  });

  router.afterEach((to) => {
    // 记录页面是否加载,如果已经加载，后续的页面切换动画等效果不在重复执行

    loadedPaths.add(to.path);

    // 关闭页面加载进度条
    if (preferences.transition.progress) {
      stopProgress();
    }
  });
}

function loginRedirect(to: RouteLocationNormalized) {
  return {
    path: LOGIN_PATH,
    query:
      to.fullPath === preferences.app.defaultHomePath
        ? {}
        : { redirect: encodeURIComponent(to.fullPath) },
    replace: true,
  };
}

/**
 * 生成并保存当前账号的菜单与动态路由
 *
 * 只负责“填充”侧栏和路由表，不决定能否访问：/profile 这类核心路由
 * 即使账号一个菜单都没有也要能渲染。菜单生成失败也不阻断已通过鉴权
 * 的核心页面，下一次普通路由导航会重试。
 */
async function initAccessMenus(
  router: Router,
  userInfo: BasicUserInfo,
  accessCodes?: string[],
) {
  const accessStore = useAccessStore();
  const codes = accessCodes ?? (await getAccessCodesApi());
  accessStore.setAccessCodes(codes);

  const { accessibleMenus, accessibleRoutes } = await generateAccess({
    roles: userInfo.roles ?? [],
    router,
    // 则会在菜单中显示，但是访问会被重定向到403
    routes: accessRoutes,
  });

  // 保存菜单信息和路由信息
  accessStore.setAccessMenus(accessibleMenus);
  accessStore.setAccessRoutes(accessibleRoutes);
  accessStore.setIsAccessChecked(true);
}

/**
 * 权限访问守卫配置
 * @param router
 */
function setupAccessGuard(router: Router) {
  router.beforeEach(async (to, from) => {
    const accessStore = useAccessStore();
    const userStore = useUserStore();
    const authStore = useAuthStore();

    // 基本路由，这些路由不需要进入权限拦截
    if (coreRouteNames.includes(to.name as string)) {
      if (to.path === LOGIN_PATH && accessStore.accessToken) {
        return decodeURIComponent(
          (to.query?.redirect as string) ||
            userStore.userInfo?.homePath ||
            preferences.app.defaultHomePath,
        );
      }

      // 基础路由默认不依赖后端菜单，但像个人中心这种页面仍然需要登录：
      // 之前 /profile 未登录也能直接渲染，等于把个人资料页暴露给了匿名访问。
      if (to.meta.requiresAuth) {
        if (!accessStore.accessToken) {
          return loginRedirect(to);
        }

        let userInfo = userStore.userInfo;
        if (!userInfo) {
          try {
            userInfo = await authStore.fetchUserInfo();
          } catch {
            // 同时清掉 refreshToken：否则刷新页面后又会拿已经失效的刷新令牌
            // 再进一次刷新流程，把失败循环拖长。
            accessStore.setAccessToken(null);
            accessStore.setRefreshToken(null);
            return loginRedirect(to);
          }
        }

        // 刷新后重建侧栏：核心路由不按菜单鉴权，但不建菜单用户就会被困在
        // 当前页（侧栏为空，无法导航到其它页面）。
        if (!accessStore.isAccessChecked) {
          try {
            await initAccessMenus(router, userInfo);
          } catch {
            // 忽略：页面本身已经通过鉴权，菜单失败留给下一次普通导航重试
          }
        }
      }

      return true;
    }

    // accessToken 检查
    if (!accessStore.accessToken) {
      // 明确声明忽略权限访问权限，则可以访问
      if (to.meta.ignoreAccess) {
        return true;
      }

      // 没有访问权限，跳转登录页面
      if (to.fullPath !== LOGIN_PATH) {
        return loginRedirect(to);
      }
      return to;
    }

    // 是否已经生成过动态路由
    if (accessStore.isAccessChecked) {
      // 没有可访问菜单的账号没有工作台这个路由，停在兜底地址只会 404
      if (
        !userStore.userInfo?.homePath &&
        to.path === preferences.app.defaultHomePath
      ) {
        return { path: NO_MENU_PATH, replace: true };
      }
      return true;
    }
    // 生成路由表
    // 当前登录用户拥有的角色标识列表
    // 权限码与用户资料一起取：刷新页面后按服务端最新授权渲染按钮，
    // 而不是沿用持久化下来的旧权限，撤权无需重新登录即可生效。
    const [userInfo, accessCodes] = await Promise.all([
      userStore.userInfo || authStore.fetchUserInfo(),
      getAccessCodesApi(),
    ]);

    await initAccessMenus(router, userInfo, accessCodes);

    const redirectPath = (from.query.redirect ??
      (to.path === preferences.app.defaultHomePath
        ? userInfo.homePath || preferences.app.defaultHomePath
        : to.fullPath)) as string;
    const resolvedPath = decodeURIComponent(redirectPath);

    // 后端返回空 homePath 表示该账号一个可访问页面都没有，
    // 此时跳到默认工作台只会 404，改为展示“无可用菜单”提示页。
    if (
      !userInfo.homePath &&
      resolvedPath === preferences.app.defaultHomePath
    ) {
      return { path: NO_MENU_PATH, replace: true };
    }

    return {
      ...router.resolve(resolvedPath),
      replace: true,
    };
  });
}

/**
 * 项目守卫配置
 * @param router
 */
function createRouterGuard(router: Router) {
  /** 通用 */
  setupCommonGuard(router);
  /** 权限访问 */
  setupAccessGuard(router);
}

export { createRouterGuard };
