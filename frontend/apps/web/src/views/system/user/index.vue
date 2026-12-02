<script setup lang="ts">
import type { DataTableColumns, FormInst, FormRules } from 'naive-ui';

import type { SystemRoleApi } from '#/api/system/role';
import type { SystemUserApi } from '#/api/system/user';

import { computed, h, onMounted, reactive, ref } from 'vue';

import { useAccess } from '@vben/access';
import { Page } from '@vben/common-ui';
import { useUserStore } from '@vben/stores';

import {
  NButton,
  NCard,
  NDataTable,
  NForm,
  NFormItem,
  NInput,
  NModal,
  NSelect,
  NSpace,
  NTag,
  useMessage,
} from 'naive-ui';

import { confirmAction } from '#/adapter/confirm';
import { getRoleOptionsApi } from '#/api/system/role';
import {
  createUserApi,
  deleteUserApi,
  getUserListApi,
  resetUserPasswordApi,
  updateUserApi,
  updateUserStatusApi,
} from '#/api/system/user';
import { formatTimeOrDash } from '#/utils/format-time';
import { createLatestList } from '#/utils/latest-list';
import { isOutcomeUnknown } from '#/utils/request-outcome';

const message = useMessage();
const userStore = useUserStore();

// 超管账号只允许超管本人重置密码。普通管理员看到的按钮隐藏，
// 后端仍会以 403 兜底，界面只是避免展示必然失败的入口。
const currentUserId = computed(() => Number(userStore.userInfo?.userId ?? 0));

function canResetPassword(row: SystemUserApi.User) {
  return (
    !row.roleCodes.includes('super_admin') || row.id === currentUserId.value
  );
}

const { hasAccessByCodes } = useAccess();

// 按钮显隐只是体验，接口仍由后端按权限码拦截。
const canCreateUser = computed(() => hasAccessByCodes(['system:user:create']));
const canUpdateUser = computed(() => hasAccessByCodes(['system:user:update']));
const canDeleteUser = computed(() => hasAccessByCodes(['system:user:delete']));
const canResetUserPassword = computed(() =>
  hasAccessByCodes(['system:user:reset-password']),
);
const canOperateUser = computed(
  () =>
    canUpdateUser.value || canResetUserPassword.value || canDeleteUser.value,
);

const page = ref(1);
const pageSize = ref(10);

const roleOptions = ref<SystemRoleApi.Option[]>([]);

const query = reactive<{
  keyword: string;
  roleId: null | number;
  status: null | number;
}>({
  keyword: '',
  roleId: null,
  status: null,
});

const statusOptions = [
  { label: '启用', value: 1 },
  { label: '禁用', value: 0 },
];

const roleSelectOptions = ref<{ label: string; value: number }[]>([]);

// 筛选条件与页码同步改、结果异步回：由 createLatestList 保证只有最新一次查询落地。
const {
  loading,
  reload: loadData,
  rows,
  total,
} = createLatestList<SystemUserApi.User>(() =>
  getUserListApi({
    keyword: query.keyword || undefined,
    page: page.value,
    pageSize: pageSize.value,
    roleId: query.roleId ?? undefined,
    status: query.status ?? undefined,
  }),
);

async function loadRoles() {
  roleOptions.value = await getRoleOptionsApi();
  roleSelectOptions.value = roleOptions.value.map((item) => ({
    label: `${item.name} (${item.code})`,
    value: item.id,
  }));
}

function handleSearch() {
  page.value = 1;
  loadData();
}

function handleReset() {
  query.keyword = '';
  query.roleId = null;
  query.status = null;
  handleSearch();
}

/* ----------------------------- 新增 / 编辑 ----------------------------- */

interface UserFormState {
  email: string;
  id: null | number;
  nickname: string;
  password: string;
  phone: string;
  remark: string;
  roleIds: number[];
  status: number;
  username: string;
}

const formRef = ref<FormInst | null>(null);
const formVisible = ref(false);
const submitting = ref(false);
const formState = reactive<UserFormState>({
  email: '',
  id: null,
  nickname: '',
  password: '',
  phone: '',
  remark: '',
  roleIds: [],
  status: 1,
  username: '',
});

const isEdit = ref(false);

const rules: FormRules = {
  username: [
    { required: true, message: '请输入用户名', trigger: ['blur', 'input'] },
    {
      pattern: /^[a-zA-Z0-9_.-]{3,32}$/,
      message: '用户名由 3-32 位字母、数字、下划线、点或短横线组成',
      trigger: ['blur', 'input'],
    },
  ],
  password: [
    {
      required: true,
      message: '请输入登录密码',
      trigger: ['blur', 'input'],
    },
    {
      pattern: /^(?=.*[a-zA-Z])(?=.*\d).{8,64}$/,
      message: '密码至少 8 位，且同时包含字母和数字',
      trigger: ['blur', 'input'],
    },
  ],
};

function resetForm() {
  formState.id = null;
  formState.username = '';
  formState.password = '';
  formState.nickname = '';
  formState.email = '';
  formState.phone = '';
  formState.remark = '';
  formState.roleIds = [];
  formState.status = 1;
}

function openCreate() {
  isEdit.value = false;
  resetForm();
  formVisible.value = true;
}

function openEdit(row: SystemUserApi.User) {
  isEdit.value = true;
  formState.id = row.id;
  formState.username = row.username;
  formState.password = '';
  formState.nickname = row.nickname;
  formState.email = row.email;
  formState.phone = row.phone;
  formState.remark = row.remark;
  formState.roleIds = [...row.roleIds];
  formState.status = row.status;
  formVisible.value = true;
}

async function handleSubmit() {
  try {
    await formRef.value?.validate();
  } catch {
    return;
  }

  submitting.value = true;
  try {
    if (isEdit.value && formState.id) {
      await updateUserApi(formState.id, {
        email: formState.email,
        nickname: formState.nickname,
        phone: formState.phone,
        remark: formState.remark,
        roleIds: formState.roleIds,
        status: formState.status,
      });
      message.success('用户信息已更新');
    } else {
      await createUserApi({
        email: formState.email,
        nickname: formState.nickname,
        password: formState.password,
        phone: formState.phone,
        remark: formState.remark,
        roleIds: formState.roleIds,
        status: formState.status,
        username: formState.username,
      });
      message.success('用户创建成功');
    }
    formVisible.value = false;
    await loadData();
  } catch (error) {
    // 超时/断网时请求可能已经提交：关闭编辑器并重新查询，避免用户
    // 看到“失败但弹窗还在”而再点一次，造出重复的用户名。
    if (isOutcomeUnknown(error)) {
      formVisible.value = false;
      await loadData();
    }
  } finally {
    submitting.value = false;
  }
}

/* ------------------------------ 重置密码 ------------------------------ */

const passwordVisible = ref(false);
const passwordTarget = ref<null | SystemUserApi.User>(null);
const passwordValue = ref('');

function openResetPassword(row: SystemUserApi.User) {
  passwordTarget.value = row;
  passwordValue.value = '';
  passwordVisible.value = true;
}

async function handleResetPassword() {
  if (!passwordTarget.value) {
    return;
  }
  if (!/^(?=.*[a-zA-Z])(?=.*\d).{8,64}$/.test(passwordValue.value)) {
    message.warning('密码至少 8 位，且同时包含字母和数字');
    return;
  }
  await resetUserPasswordApi(passwordTarget.value.id, passwordValue.value);
  message.success('密码已重置，该用户需要重新登录');
  passwordVisible.value = false;
}

/* ------------------------------ 状态 / 删除 ------------------------------ */

async function handleToggleStatus(row: SystemUserApi.User) {
  const next = row.status === 1 ? 0 : 1;
  await updateUserStatusApi(row.id, next);
  row.status = next;
  message.success(next === 1 ? '用户已启用' : '用户已禁用');
}

/** 正在删除的用户；期间删除按钮显示 loading 并禁用，避免重复提交。 */
const deleteLoadingId = ref<null | number>(null);

async function handleDelete(row: SystemUserApi.User) {
  const confirmed = await confirmAction({
    cancelText: '取消',
    confirmText: '删除',
    content: `删除用户「${row.username}」后该账号会立即下线，其角色绑定一并移除，且无法恢复。`,
    title: '删除用户',
  });
  if (!confirmed) {
    return;
  }

  deleteLoadingId.value = row.id;
  try {
    await deleteUserApi(row.id);
    message.success('用户已删除');
    if (rows.value.length === 1 && page.value > 1) {
      page.value -= 1;
    }
    await loadData();
  } catch (error) {
    // 结果未知时不能当成“没删掉”：重新查询，让界面回到服务端的真相。
    if (isOutcomeUnknown(error)) {
      await loadData();
    }
  } finally {
    deleteLoadingId.value = null;
  }
}

/* -------------------------------- 表格列 -------------------------------- */

const columns: DataTableColumns<SystemUserApi.User> = [
  { key: 'id', title: 'ID', width: 70 },
  { key: 'username', title: '用户名', minWidth: 120 },
  { key: 'nickname', title: '昵称', minWidth: 120 },
  {
    key: 'roleNames',
    title: '角色',
    minWidth: 160,
    render: (row) =>
      h(
        NSpace,
        { size: 4 },
        {
          default: () =>
            row.roleNames.map((name, index) =>
              h(
                NTag,
                {
                  key: row.roleIds[index] ?? name,
                  size: 'small',
                  type: 'info',
                },
                { default: () => name },
              ),
            ),
        },
      ),
  },
  {
    key: 'status',
    title: '状态',
    width: 90,
    render: (row) =>
      h(
        NTag,
        { size: 'small', type: row.status === 1 ? 'success' : 'error' },
        { default: () => (row.status === 1 ? '启用' : '禁用') },
      ),
  },
  {
    key: 'lastLoginAt',
    title: '最后登录',
    minWidth: 170,
    render: (row) => formatTimeOrDash(row.lastLoginAt),
  },
  {
    key: 'actions',
    title: '操作',
    width: 260,
    render: (row) =>
      h(
        NSpace,
        { size: 4 },
        {
          default: () => [
            canUpdateUser.value &&
              h(
                NButton,
                {
                  size: 'small',
                  text: true,
                  type: 'primary',
                  onClick: () => openEdit(row),
                },
                { default: () => '编辑' },
              ),
            canResetUserPassword.value &&
              canResetPassword(row) &&
              h(
                NButton,
                {
                  size: 'small',
                  text: true,
                  onClick: () => openResetPassword(row),
                },
                { default: () => '重置密码' },
              ),
            canUpdateUser.value &&
              h(
                NButton,
                {
                  size: 'small',
                  text: true,
                  onClick: () => handleToggleStatus(row),
                },
                { default: () => (row.status === 1 ? '禁用' : '启用') },
              ),
            canDeleteUser.value &&
              h(
                NButton,
                {
                  disabled: deleteLoadingId.value !== null,
                  loading: deleteLoadingId.value === row.id,
                  size: 'small',
                  text: true,
                  type: 'error',
                  onClick: () => handleDelete(row),
                },
                { default: () => '删除' },
              ),
          ],
        },
      ),
  },
];

// 没有任何操作权限时整列隐藏，避免只读账号看到空“操作”列。
const visibleColumns = computed(() =>
  canOperateUser.value
    ? columns
    : columns.filter(
        (column) => !('key' in column) || column.key !== 'actions',
      ),
);

const pagination = computed(() => ({
  itemCount: total.value,
  page: page.value,
  pageSize: pageSize.value,
  pageSizes: [10, 20, 50],
  showSizePicker: true,
  onChange: (value: number) => {
    page.value = value;
    loadData();
  },
  onUpdatePageSize: (value: number) => {
    pageSize.value = value;
    page.value = 1;
    loadData();
  },
}));

onMounted(async () => {
  await Promise.all([loadRoles(), loadData()]);
});
</script>

<template>
  <Page description="维护后台用户及其角色归属" title="用户管理">
    <NCard size="small">
      <template #header>
        <NSpace>
          <NInput
            v-model:value="query.keyword"
            clearable
            placeholder="用户名 / 昵称 / 邮箱"
            style="width: 220px"
            @keyup.enter="handleSearch"
          />
          <NSelect
            v-model:value="query.status"
            clearable
            :options="statusOptions"
            placeholder="状态"
            style="width: 120px"
          />
          <NSelect
            v-model:value="query.roleId"
            clearable
            :options="roleSelectOptions"
            placeholder="角色"
            style="width: 200px"
          />
          <NButton type="primary" @click="handleSearch">查询</NButton>
          <NButton @click="handleReset">重置</NButton>
        </NSpace>
      </template>
      <template #header-extra>
        <NButton v-if="canCreateUser" type="primary" @click="openCreate">
          新增用户
        </NButton>
      </template>

      <NDataTable
        :columns="visibleColumns"
        :data="rows"
        :loading="loading"
        :pagination="pagination"
        :remote="true"
        :row-key="(row: SystemUserApi.User) => row.id"
        :scroll-x="1100"
      />
    </NCard>

    <NModal
      v-model:show="formVisible"
      :title="isEdit ? '编辑用户' : '新增用户'"
      preset="card"
      style="width: 560px"
    >
      <NForm
        ref="formRef"
        :model="formState"
        :rules="isEdit ? { ...rules, password: [] } : rules"
        label-placement="left"
        label-width="90"
      >
        <NFormItem label="用户名" path="username">
          <NInput
            v-model:value="formState.username"
            :disabled="isEdit"
            placeholder="登录账号，创建后不可修改"
          />
        </NFormItem>
        <NFormItem v-if="!isEdit" label="登录密码" path="password">
          <NInput
            v-model:value="formState.password"
            placeholder="至少 8 位，包含字母和数字"
            type="password"
          />
        </NFormItem>
        <NFormItem label="昵称" path="nickname">
          <NInput v-model:value="formState.nickname" placeholder="显示名称" />
        </NFormItem>
        <NFormItem label="邮箱" path="email">
          <NInput v-model:value="formState.email" placeholder="选填" />
        </NFormItem>
        <NFormItem label="手机号" path="phone">
          <NInput v-model:value="formState.phone" placeholder="选填" />
        </NFormItem>
        <NFormItem label="角色" path="roleIds">
          <NSelect
            v-model:value="formState.roleIds"
            :options="roleSelectOptions"
            multiple
            placeholder="可分配多个角色"
          />
        </NFormItem>
        <NFormItem label="状态" path="status">
          <NSelect v-model:value="formState.status" :options="statusOptions" />
        </NFormItem>
        <NFormItem label="备注" path="remark">
          <NInput
            v-model:value="formState.remark"
            placeholder="选填"
            type="textarea"
          />
        </NFormItem>
      </NForm>
      <template #footer>
        <NSpace justify="end">
          <NButton @click="formVisible = false">取消</NButton>
          <NButton :loading="submitting" type="primary" @click="handleSubmit">
            保存
          </NButton>
        </NSpace>
      </template>
    </NModal>

    <NModal
      v-model:show="passwordVisible"
      preset="card"
      style="width: 420px"
      title="重置密码"
    >
      <NForm label-placement="left" label-width="90">
        <NFormItem label="用户名">
          <span>{{ passwordTarget?.username }}</span>
        </NFormItem>
        <NFormItem label="新密码">
          <NInput
            v-model:value="passwordValue"
            placeholder="至少 8 位，包含字母和数字"
            type="password"
          />
        </NFormItem>
      </NForm>
      <template #footer>
        <NSpace justify="end">
          <NButton @click="passwordVisible = false">取消</NButton>
          <NButton type="primary" @click="handleResetPassword">确定</NButton>
        </NSpace>
      </template>
    </NModal>
  </Page>
</template>
