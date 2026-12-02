<script setup lang="ts">
import type {
  DataTableColumns,
  FormInst,
  FormRules,
  TreeSelectOption,
} from 'naive-ui';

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
  NSelect,
  NSpace,
  NTag,
  NTreeSelect,
  useMessage,
} from 'naive-ui';

import { confirmAction } from '#/adapter/confirm';
import {
  createMenuApi,
  deleteMenuApi,
  getMenuTreeApi,
  updateMenuApi,
} from '#/api/system/menu';
import { isOutcomeUnknown } from '#/utils/request-outcome';

const message = useMessage();
const { hasAccessByCodes } = useAccess();

// 按钮显隐只是体验，接口仍由后端按权限码拦截。
const canCreateMenu = computed(() => hasAccessByCodes(['system:menu:create']));
const canUpdateMenu = computed(() => hasAccessByCodes(['system:menu:update']));
const canDeleteMenu = computed(() => hasAccessByCodes(['system:menu:delete']));
const canOperateMenu = computed(
  () => canCreateMenu.value || canUpdateMenu.value || canDeleteMenu.value,
);

const loading = ref(false);
const tree = ref<SystemMenuApi.Menu[]>([]);

const typeOptions = [
  { label: '目录', value: 'catalog' },
  { label: '菜单', value: 'menu' },
  { label: '按钮', value: 'button' },
  { label: '内嵌', value: 'embedded' },
  { label: '外链', value: 'link' },
];

const statusOptions = [
  { label: '启用', value: 1 },
  { label: '禁用', value: 0 },
];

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

/* ---------------------------- 父级选择数据源 ---------------------------- */

function toParentOptions(
  list: SystemMenuApi.Menu[],
  excludeId: null | number,
): TreeSelectOption[] {
  const options: TreeSelectOption[] = [];
  for (const item of list) {
    if (item.type === 'button' || item.id === excludeId) {
      continue;
    }
    options.push({
      key: item.id,
      label: item.title,
      children: item.children?.length
        ? toParentOptions(item.children, excludeId)
        : undefined,
    });
  }
  return options;
}

/* ----------------------------- 新增 / 编辑 ----------------------------- */

interface MenuFormState {
  affixTab: boolean;
  component: string;
  icon: string;
  id: null | number;
  keepAlive: boolean;
  link: string;
  name: string;
  parentId: null | number;
  path: string;
  permission: string;
  redirect: string;
  sort: number;
  status: number;
  title: string;
  type: string;
  visible: boolean;
}

function emptyForm(): MenuFormState {
  return {
    affixTab: false,
    component: '',
    icon: '',
    id: null,
    keepAlive: false,
    link: '',
    name: '',
    parentId: null,
    path: '',
    permission: '',
    redirect: '',
    sort: 0,
    status: 1,
    title: '',
    type: 'menu',
    visible: true,
  };
}

const formRef = ref<FormInst | null>(null);
const formVisible = ref(false);
const submitting = ref(false);
const isEdit = ref(false);
const editingBuiltIn = ref(false);
const form = ref<MenuFormState>(emptyForm());

const parentOptions = computed(() =>
  toParentOptions(tree.value, form.value.id),
);

const rules: FormRules = {
  name: [
    { required: true, message: '请输入路由名称', trigger: ['blur', 'input'] },
    {
      pattern: /^[A-Za-z][A-Za-z0-9_-]{1,63}$/,
      message: '路由名称需以字母开头，可包含字母、数字、下划线和短横线',
      trigger: ['blur', 'input'],
    },
  ],
  title: [
    { required: true, message: '请输入菜单标题', trigger: ['blur', 'input'] },
  ],
};

function openCreate(parent?: SystemMenuApi.Menu) {
  isEdit.value = false;
  editingBuiltIn.value = false;
  form.value = emptyForm();
  if (parent) {
    form.value.parentId = parent.id;
    form.value.type = parent.type === 'catalog' ? 'menu' : 'button';
  }
  formVisible.value = true;
}

function openEdit(row: SystemMenuApi.Menu) {
  isEdit.value = true;
  editingBuiltIn.value = row.builtIn;
  form.value = {
    affixTab: row.affixTab,
    component: row.component,
    icon: row.icon,
    id: row.id,
    keepAlive: row.keepAlive,
    link: row.link,
    name: row.name,
    parentId: row.parentId === 0 ? null : row.parentId,
    path: row.path,
    permission: row.permission,
    redirect: row.redirect,
    sort: row.sort,
    status: row.status,
    title: row.title,
    type: row.type,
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
  const payload: SystemMenuApi.Params = {
    affixTab: state.affixTab,
    component: state.component,
    icon: state.icon,
    keepAlive: state.keepAlive,
    link: state.link,
    name: state.name,
    parentId: state.parentId ?? 0,
    path: state.path,
    permission: state.permission,
    redirect: state.redirect,
    sort: state.sort,
    status: state.status,
    title: state.title,
    type: state.type as SystemMenuApi.MenuType,
    visible: state.visible,
  };

  submitting.value = true;
  try {
    if (isEdit.value && state.id) {
      await updateMenuApi(state.id, payload);
      message.success('菜单已更新');
    } else {
      await createMenuApi(payload);
      message.success('菜单创建成功');
    }
    formVisible.value = false;
    await loadData();
  } catch (error) {
    // 超时/断网时请求可能已经提交：关闭编辑器并重新查询，避免用户
    // 看到“失败但弹窗还在”而再点一次，造出重复的菜单。
    if (isOutcomeUnknown(error)) {
      formVisible.value = false;
      await loadData();
    }
  } finally {
    submitting.value = false;
  }
}

/** 正在删除的菜单；期间删除按钮显示 loading 并禁用，避免重复提交。 */
const deleteLoadingId = ref<null | number>(null);

async function handleDelete(row: SystemMenuApi.Menu) {
  const confirmed = await confirmAction({
    cancelText: '取消',
    confirmText: '删除',
    content: `删除菜单「${row.title}」后，对应路由与按钮权限不再可用，已授予各角色的该菜单授权也会一并移除，且无法恢复。`,
    title: '删除菜单',
  });
  if (!confirmed) {
    return;
  }

  deleteLoadingId.value = row.id;
  try {
    await deleteMenuApi(row.id);
    message.success('菜单已删除');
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
    width: 210,
    render: (row) =>
      h(
        NSpace,
        { size: 4 },
        {
          default: () => [
            canUpdateMenu.value &&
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
            canCreateMenu.value &&
              h(
                NButton,
                {
                  disabled: row.type !== 'catalog' && row.type !== 'menu',
                  size: 'small',
                  text: true,
                  onClick: () => openCreate(row),
                },
                { default: () => '新增子项' },
              ),
            canDeleteMenu.value &&
              h(
                NButton,
                {
                  disabled: row.builtIn || deleteLoadingId.value !== null,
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
  canOperateMenu.value
    ? columns
    : columns.filter(
        (column) => !('key' in column) || column.key !== 'actions',
      ),
);

onMounted(loadData);
</script>

<template>
  <Page description="菜单同时决定侧边栏结构与按钮级权限码" title="菜单管理">
    <NCard size="small">
      <template #header>
        <span class="text-gray-500">按树形结构维护目录、菜单与按钮权限</span>
      </template>
      <template #header-extra>
        <NSpace>
          <NButton @click="loadData">刷新</NButton>
          <NButton v-if="canCreateMenu" type="primary" @click="openCreate()">
            新增菜单
          </NButton>
        </NSpace>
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
      :title="isEdit ? '编辑菜单' : '新增菜单'"
      preset="card"
      style="width: 620px"
    >
      <NAlert
        v-if="isEdit && editingBuiltIn"
        :show-icon="false"
        class="mb-3"
        type="warning"
      >
        内置菜单的结构（类型、名称、上级、路径、组件、权限标识）由代码维护；这里只能调整标题、图标、排序、显示与缓存。
      </NAlert>
      <NForm
        ref="formRef"
        :model="form"
        :rules="rules"
        label-placement="left"
        label-width="100"
      >
        <NFormItem label="上级菜单" path="parentId">
          <NTreeSelect
            v-model:value="form.parentId"
            clearable
            :disabled="isEdit && editingBuiltIn"
            :options="parentOptions"
            placeholder="不选表示顶级菜单"
          />
        </NFormItem>
        <NFormItem label="类型" path="type">
          <NSelect
            v-model:value="form.type"
            :disabled="isEdit && editingBuiltIn"
            :options="typeOptions"
          />
        </NFormItem>
        <NFormItem label="标题" path="title">
          <NInput
            v-model:value="form.title"
            placeholder="显示在菜单/面包屑上的名称"
          />
        </NFormItem>
        <NFormItem label="路由名称" path="name">
          <NInput
            v-model:value="form.name"
            :disabled="isEdit && editingBuiltIn"
            placeholder="全局唯一的英文名称，例如 SystemUser"
          />
        </NFormItem>
        <NFormItem label="访问路径" path="path">
          <NInput
            v-model:value="form.path"
            :disabled="isEdit && editingBuiltIn"
            placeholder="以 / 开头，例如 /system/user"
          />
        </NFormItem>
        <NFormItem label="页面组件" path="component">
          <NInput
            v-model:value="form.component"
            :disabled="isEdit && editingBuiltIn"
            placeholder="相对 views 的路径，例如 /system/user/index"
          />
        </NFormItem>
        <NFormItem label="重定向" path="redirect">
          <NInput
            v-model:value="form.redirect"
            placeholder="选填，默认取第一个子菜单"
          />
        </NFormItem>
        <NFormItem label="外链地址" path="link">
          <NInput
            v-model:value="form.link"
            :disabled="isEdit && editingBuiltIn"
            placeholder="https://example.com"
          />
        </NFormItem>
        <NFormItem label="权限码" path="permission">
          <NInput
            v-model:value="form.permission"
            :disabled="isEdit && editingBuiltIn"
            placeholder="按钮类菜单必填，例如 system:user:create"
          />
        </NFormItem>
        <NFormItem label="图标" path="icon">
          <NInput v-model:value="form.icon" placeholder="例如 lucide:users" />
        </NFormItem>
        <NFormItem label="排序" path="sort">
          <NInputNumber v-model:value="form.sort" :min="0" />
        </NFormItem>
        <NFormItem label="状态" path="status">
          <NSelect v-model:value="form.status" :options="statusOptions" />
        </NFormItem>
        <NFormItem label="显示与缓存">
          <NSpace>
            <NCheckbox v-model:checked="form.visible">显示在菜单</NCheckbox>
            <NCheckbox v-model:checked="form.keepAlive">页面缓存</NCheckbox>
            <NCheckbox v-model:checked="form.affixTab">固定标签页</NCheckbox>
          </NSpace>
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
