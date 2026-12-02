<script setup lang="ts">
import type { ProfileResult } from '#/api';

import { computed, onMounted, ref } from 'vue';

import { NButton, NTag } from 'naive-ui';

import { getProfileApi } from '#/api';
import { maskEmail, maskPhone } from '#/utils/mask';

type TagType = 'default' | 'error' | 'info' | 'success' | 'warning';

interface SecurityItem {
  action?: string;
  description: string;
  label: string;
  tag: string;
  tagType: TagType;
}

const emit = defineEmits<{
  changeTab: [string];
}>();

const profile = ref<null | ProfileResult>(null);

const items = computed((): SecurityItem[] => {
  const email = profile.value?.email?.trim() ?? '';
  const phone = profile.value?.phone?.trim() ?? '';

  return [
    {
      action: '修改密码',
      description: '修改后该账号的全部会话会立即退出，需要用新密码重新登录。',
      label: '账户密码',
      // 后端没有“是否设置密码”的字段：password_hash 非空且只支持账号密码登录，
      // 所以这里恒为已设置，不存在未设置密码的账号。
      tag: '已设置',
      tagType: 'success',
    },
    {
      description: email
        ? `已绑定：${maskEmail(email)}（仅作为联系方式，不参与登录校验）`
        : '尚未填写，可在“基本设置”中补充。',
      label: '备用邮箱',
      tag: email ? '已绑定' : '未填写',
      tagType: email ? 'success' : 'default',
    },
    {
      description: phone
        ? `已绑定：${maskPhone(phone)}（仅作为联系方式，不参与登录校验）`
        : '尚未填写，可在“基本设置”中补充。',
      label: '密保手机',
      tag: phone ? '已绑定' : '未填写',
      tagType: phone ? 'success' : 'default',
    },
    {
      description: '当前版本未提供二次验证，后续版本补充。',
      label: '多因素认证 (MFA)',
      tag: '暂未开放',
      tagType: 'default',
    },
  ];
});

onMounted(async () => {
  profile.value = await getProfileApi();
});
</script>
<template>
  <div class="max-w-xl space-y-4">
    <section
      v-for="item in items"
      :key="item.label"
      class="rounded-lg border p-4"
    >
      <div class="flex items-center justify-between gap-4">
        <div class="flex items-center gap-2">
          <span class="text-base font-medium">{{ item.label }}</span>
          <NTag :bordered="false" size="small" :type="item.tagType">
            {{ item.tag }}
          </NTag>
        </div>
        <NButton
          v-if="item.action"
          size="small"
          text
          type="primary"
          @click="emit('changeTab', 'password')"
        >
          {{ item.action }}
        </NButton>
      </div>
      <p class="mt-2 text-sm opacity-70">{{ item.description }}</p>
    </section>
  </div>
</template>
