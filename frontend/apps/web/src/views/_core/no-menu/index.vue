<script setup lang="ts">
import { Page } from '@vben/common-ui';

import { NButton, NResult } from 'naive-ui';

import { useAuthStore } from '#/store';

defineOptions({ name: 'NoMenu' });

const authStore = useAuthStore();
</script>

<template>
  <Page description="当前账号没有任何可访问的页面" title="无可用菜单">
    <NResult
      description="请联系管理员为你的角色分配菜单权限；授权后重新登录即可进入。"
      status="warning"
      title="当前账号没有可用的菜单"
    >
      <template #footer>
        <NButton @click="authStore.logout(false)">退出登录</NButton>
      </template>
    </NResult>
  </Page>
</template>
