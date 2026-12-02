<script setup lang="ts">
import type { DataTableColumns, FormInst, FormRules } from 'naive-ui';

import type { SystemMenuApi } from '#/api/system/menu';

import { computed, h, onMounted, ref } from 'vue';

import { useAccess } from '@vben/access';
import { Page } from '@vben/common-ui';

import {
  NAlert,
  NButton,
  NCard,
  NCheckbox,
  NDataTable,
  NForm,
  NFormItem,
  NInput,
  NInputNumber,
  NModal,
  NSpace,
  NTag,
  useMessage,
} from 'naive-ui';

import { getMenuTreeApi, updateMenuApi } from '#/api/system/menu';
import { isOutcomeUnknown } from '#/utils/request-outcome';

const message = useMessage();
const { hasAccessByCodes } = useAccess();

// 菜单结构由 seed/代码维护，后台只允许调整展示。
const canUpdateMenu = computed(() => hasAccessByCodes(['system:menu:update']));

const loading = ref(false);
const tree = ref<SystemMenuApi.Menu[]>([]);

const typeMeta: Record<
  string,
  { text: string; type: 'default' | 'error' | 'info' | 'success' | 'warning' }
> = {
  button: { text: '按钮', type: 'warning' },
  catalog: { text: '目录', type: 'info' },
  embedded: { text: '内嵌', type: 'default' },
  link: { text: '外链', type: 'default' },
  menu: { text: '菜单', type: 'success' },
};

async function loadData() {
  loading.value = true;
  try {
    tree.value = await getMenuTreeApi();
  } finally {
    loading.value = false;
  }
}

/* ----------------------------- 调整展示字段 ----------------------------- */

interface DisplayFormState {
  id: number;
  sort: number;
  title: string;
  visible: boolean;
}

const formRef = ref<FormInst | null>(null);
const formVisible = ref(false);
const submitting = ref(false);
const form = ref<DisplayFormState>({
  id: 0,
  sort: 0,
  title: '',
  visible: true,
});

const rules: FormRules = {
  title: [
    { required: true, message: '请输入菜单标题', trigger: ['blur', 'input'] },
  ],
};

function openEdit(row: SystemMenuApi.Menu) {
  form.value = {
    id: row.id,
    sort: row.sort,
    title: row.title,
    visible: row.visible,
  };
  formVisible.value = true;
}

async function handleSubmit() {
  try {
    await formRef.value?.validate();
  } catch {
    return;
  }

  const state = form.value;
  submitting.value = true;
  try {
    await updateMenuApi(state.id, {
      sort: state.sort,
      title: state.title,
      visible: state.visible,
    });
    message.success('菜单展示已更新');
    formVisible.value = false;
    await loadData();
  } catch (error) {
    // 超时/断网时请求可能已经提交：关闭编辑器并重新查询，避免用户
    // 看到“失败但弹窗还在”而再点一次。
    if (isOutcomeUnknown(error)) {
      formVisible.value = false;
      await loadData();
    }
  } finally {
    submitting.value = false;
  }
}

/* -------------------------------- 表格列 -------------------------------- */

const columns: DataTableColumns<SystemMenuApi.Menu> = [
  {
    key: 'title',
    title: '标题',
    minWidth: 200,
    render: (row) =>
      row.builtIn
        ? h(
            NSpace,
            { align: 'center', size: 4 },
            {
              default: () => [
                h('span', row.title),
                h(
                  NTag,
                  { size: 'small', type: 'info' },
                  { default: () => '内置' },
                ),
              ],
            },
          )
        : row.title,
  },
  {
    key: 'type',
    title: '类型',
    width: 90,
    render: (row) => {
      const meta = typeMeta[row.type] ?? {
        text: row.type,
        type: 'default' as const,
      };
      return h(
        NTag,
        { size: 'small', type: meta.type },
        { default: () => meta.text },
      );
    },
  },
  { key: 'name', title: '路由名称', minWidth: 150 },
  { key: 'path', title: '路径', minWidth: 150 },
  { key: 'component', title: '组件', minWidth: 180 },
  { key: 'permission', title: '权限码', minWidth: 180 },
  { key: 'sort', title: '排序', width: 80 },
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
    key: 'actions',
    title: '操作',
    width: 110,
    render: (row) =>
      canUpdateMenu.value
        ? h(
            NButton,
            {
              size: 'small',
              text: true,
              type: 'primary',
              onClick: () => openEdit(row),
            },
            { default: () => '调整展示' },
          )
        : null,
  },
];

// 没有调整权限时整列隐藏，避免只读账号看到空“操作”列。
const visibleColumns = computed(() =>
  canUpdateMenu.value
    ? columns
    : columns.filter(
        (column) => !('key' in column) || column.key !== 'actions',
      ),
);

onMounted(loadData);
</script>

<template>
  <Page
    description="菜单结构由代码维护，这里只调整标题、排序和是否显示"
    title="菜单管理"
  >
    <NCard size="small">
      <template #header>
        <span class="text-gray-500">
          菜单的类型、路径、组件、权限码、上级和启停状态由 seed/代码定义
        </span>
      </template>
      <template #header-extra>
        <NButton @click="loadData">刷新</NButton>
      </template>

      <NDataTable
        :columns="visibleColumns"
        :data="tree"
        :loading="loading"
        :row-key="(row: SystemMenuApi.Menu) => row.id"
        :scroll-x="1200"
        default-expand-all
      />
    </NCard>

    <NModal
      v-model:show="formVisible"
      preset="card"
      style="width: 480px"
      title="调整菜单展示"
    >
      <NAlert :show-icon="false" class="mb-3" type="info">
        菜单结构由代码维护。这里只能改标题、排序和是否显示，改不了类型、路径、权限码或启停状态。
      </NAlert>
      <NForm
        ref="formRef"
        :model="form"
        :rules="rules"
        label-placement="left"
        label-width="90"
      >
        <NFormItem label="标题" path="title">
          <NInput
            v-model:value="form.title"
            placeholder="显示在菜单/面包屑上的名称"
          />
        </NFormItem>
        <NFormItem label="排序" path="sort">
          <NInputNumber v-model:value="form.sort" :min="0" />
        </NFormItem>
        <NFormItem label="显示">
          <NCheckbox v-model:checked="form.visible">显示在菜单</NCheckbox>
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
  </Page>
</template>
