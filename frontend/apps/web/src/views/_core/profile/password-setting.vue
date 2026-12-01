<script setup lang="ts">
import type { Recordable } from '@vben/types';

import type { VbenFormSchema } from '#/adapter/form';

import { computed, ref } from 'vue';

import { ProfilePasswordSetting, z } from '@vben/common-ui';

import { message } from '#/adapter/naive';
import { changePasswordApi } from '#/api';
import { useAuthStore } from '#/store';

const authStore = useAuthStore();
const submitting = ref(false);

const formSchema = computed((): VbenFormSchema[] => {
  return [
    {
      fieldName: 'oldPassword',
      label: '旧密码',
      component: 'VbenInputPassword',
      componentProps: {
        placeholder: '请输入旧密码',
      },
      rules: z
        .string({ required_error: '请输入旧密码' })
        .min(1, { message: '请输入旧密码' }),
    },
    {
      fieldName: 'newPassword',
      label: '新密码',
      component: 'VbenInputPassword',
      componentProps: {
        passwordStrength: true,
        placeholder: '请输入新密码',
      },
      // 与后端 password.Hasher 的策略保持一致：
      // 至少 8 个字符、最多 72 字节（bcrypt 限制）、同时包含字母和数字。
      rules: z
        .string({ required_error: '请输入新密码' })
        .min(1, { message: '请输入新密码' })
        .regex(/^(?=.*[a-zA-Z])(?=.*\d)/, {
          message: '密码必须同时包含字母和数字',
        })
        .refine((value) => [...value].length >= 8, {
          message: '密码长度不能少于 8 位',
        })
        .refine(
          (value) => new TextEncoder().encode(value).length <= 72,
          { message: '密码长度不能超过 72 个字节' },
        ),
    },
    {
      fieldName: 'confirmPassword',
      label: '确认密码',
      component: 'VbenInputPassword',
      componentProps: {
        passwordStrength: true,
        placeholder: '请再次输入新密码',
      },
      dependencies: {
        rules(values) {
          const { newPassword } = values;
          return z
            .string({ required_error: '请再次输入新密码' })
            .min(1, { message: '请再次输入新密码' })
            .refine((value) => value === newPassword, {
              message: '两次输入的密码不一致',
            });
        },
        triggerFields: ['newPassword'],
      },
    },
  ];
});

async function handleSubmit(values: Recordable<any>) {
  if (submitting.value) {
    return;
  }

  submitting.value = true;
  try {
    await changePasswordApi({
      oldPassword: values.oldPassword,
      newPassword: values.newPassword,
    });

    message.success('密码修改成功，请使用新密码重新登录');

    // 后端修改密码时会注销该账号的全部会话（含当前会话），
    // 因此不能调用 /auth/logout：当前 token 已失效，只会触发 401 刷新流程。
    // 这里只清理本地登录态并回到登录页。
    await authStore.logoutLocal();
  } catch {
    // 错误提示由 request 拦截器统一处理，保留表单内容供用户修改
  } finally {
    submitting.value = false;
  }
}
</script>
<template>
  <ProfilePasswordSetting
    class="w-1/3"
    :form-schema="formSchema"
    :loading="submitting"
    @submit="handleSubmit"
  />
</template>
