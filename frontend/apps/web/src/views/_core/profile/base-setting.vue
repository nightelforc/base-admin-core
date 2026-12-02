<script setup lang="ts">
import type { Recordable } from '@vben/types';

import type { VbenFormSchema } from '#/adapter/form';
import type { ProfileResult } from '#/api';

import { computed, onMounted, ref } from 'vue';

import { ProfileBaseSetting, z } from '@vben/common-ui';
import { useUserStore } from '@vben/stores';

import { message } from '#/adapter/naive';
import { getProfileApi, updateProfileApi } from '#/api';

const EMAIL_PATTERN = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

const profileBaseSettingRef = ref();
const submitting = ref(false);
const userStore = useUserStore();

const formSchema = computed((): VbenFormSchema[] => {
  return [
    {
      fieldName: 'username',
      component: 'Input',
      componentProps: {
        // 用户名由服务端维护，个人中心只读展示
        disabled: true,
      },
      label: '用户名',
    },
    {
      fieldName: 'nickname',
      component: 'Input',
      componentProps: {
        maxlength: 64,
        placeholder: '请输入昵称',
      },
      label: '昵称',
      rules: z.string().max(64, { message: '昵称不能超过 64 个字符' }),
    },
    {
      fieldName: 'email',
      component: 'Input',
      componentProps: {
        maxlength: 128,
        placeholder: '请输入邮箱',
      },
      label: '邮箱',
      rules: z
        .string()
        .max(128, { message: '邮箱不能超过 128 个字符' })
        .refine((value) => value === '' || EMAIL_PATTERN.test(value), {
          message: '邮箱格式不正确',
        }),
    },
    {
      fieldName: 'phone',
      component: 'Input',
      componentProps: {
        maxlength: 32,
        placeholder: '请输入手机号',
      },
      label: '手机',
      rules: z.string().max(32, { message: '手机号不能超过 32 个字符' }),
    },
  ];
});

/** 把服务端最新的资料回填到表单，避免用户看到提交前的旧值 */
function applyProfile(profile: ProfileResult) {
  profileBaseSettingRef.value?.getFormApi().setValues({
    email: profile.email,
    nickname: profile.nickname,
    phone: profile.phone,
    username: profile.username,
  });
}

onMounted(async () => {
  applyProfile(await getProfileApi());
});

async function handleSubmit(values: Recordable<any>) {
  if (submitting.value) {
    return;
  }

  submitting.value = true;
  try {
    const profile = await updateProfileApi({
      email: String(values.email ?? '').trim(),
      nickname: String(values.nickname ?? '').trim(),
      phone: String(values.phone ?? '').trim(),
    });

    applyProfile(profile);

    // 顶栏昵称、头像、角色读的是 store，这里同步一次，免得 refresh 之后才更新
    const userInfo = userStore.userInfo;
    if (userInfo) {
      userStore.setUserInfo({
        ...userInfo,
        avatar: profile.avatar,
        realName: profile.realName || profile.nickname || profile.username,
        roles: profile.roles ?? [],
      });
    }

    message.success('保存成功');
  } catch {
    // 错误提示由 request 拦截器统一处理，保留表单内容供用户修改
  } finally {
    submitting.value = false;
  }
}
</script>
<template>
  <ProfileBaseSetting
    ref="profileBaseSettingRef"
    :form-schema="formSchema"
    @submit="handleSubmit"
  />
</template>
