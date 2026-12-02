<script setup lang="ts">
import type {
  DataTableColumns,
  FormInst,
  FormRules,
  TreeOption,
} from 'naive-ui';

import type { SystemMenuApi } from '#/api/system/menu';
import type { SystemRoleApi } from '#/api/system/role';

import { computed, h, onMounted, reactive, ref } from 'vue';

import { useAccess } from '@vben/access';
import { Page } from '@vben/common-ui';

import {
  NAlert,
  NButton,
  NCard,
  NDataTable,
  NDrawer,
  NDrawerContent,
  NForm,
  NFormItem,
  NInput,
  NInputNumber,
  NModal,
  NSelect,
  NSpace,
  NTag,
  NTree,
  useMessage,
} from 'naive-ui';

import { confirmAction } from '#/adapter/confirm';
import {
  assignRoleMenusApi,
  copyRoleApi,
  createRoleApi,
  deleteRoleApi,
  getRoleListApi,
  getRoleMenusApi,
  updateRoleApi,
} from '#/api/system/role';
import { createLatestList } from '#/utils/latest-list';
import { createLatestRequest } from '#/utils/latest-request';
import { isOutcomeUnknown } from '#/utils/request-outcome';

const message = useMessage();
const { hasAccessByCodes } = useAccess();

// 按钮显隐只是体验，接口仍由后端按权限码拦截；这里只负责别把无权入口摆给用户。
const canCreateRole = computed(() => hasAccessByCodes(['system:role:create']));
const canUpdateRole = computed(() => hasAccessByCodes(['system:role:update']));
const canDeleteRole = computed(() => hasAccessByCodes(['system:role:delete']));
const canAssignRole = computed(() => hasAccessByCodes(['system:role:assign']));
const canCopyRole = computed(() => hasAccessByCodes(['system:role:copy']));
const canOperateRole = computed(
  () =>
    canUpdateRole.value ||
    canAssignRole.value ||
    canCopyRole.value ||
    canDeleteRole.value,
);

const page = ref(1);
const pageSize = ref(10);

const query = reactive<{ keyword: string; status: null | number }>({
  keyword: '',
  status: null,
});

const statusOptions = [
  { label: '启用', value: 1 },
  { label: '禁用', value: 0 },
];

// 筛选条件与页码同步改、结果异步回：由 createLatestList 保证只有最新一次查询落地。
const {
  loading,
  reload: loadData,
  rows,
  total,
} = createLatestList<SystemRoleApi.Role>(() =>
  getRoleListApi({
    keyword: query.keyword || undefined,
    page: page.value,
    pageSize: pageSize.value,
    status: query.status ?? undefined,
  }),
);

function handleSearch() {
  page.value = 1;
  loadData();
}

function handleReset() {
  query.keyword = '';
  query.status = null;
  handleSearch();
}

/* ----------------------------- 新增 / 编辑 ----------------------------- */

interface RoleFormState {
  code: string;
  description: string;
  id: null | number;
  name: string;
  sort: number;
  status: number;
}

const formRef = ref<FormInst | null>(null);
const formVisible = ref(false);
const submitting = ref(false);
const isEdit = ref(false);
const editingBuiltIn = ref(false);
// 复制角色：提交时改用独立接口，由后端在事务里建角色并复制菜单授权。
const copySourceId = ref<null | number>(null);
const formState = reactive<RoleFormState>({
  code: '',
  description: '',
  id: null,
  name: '',
  sort: 0,
  status: 1,
});

const rules: FormRules = {
  code: [
    { required: true, message: '请输入角色标识', trigger: ['blur', 'input'] },
    {
      pattern: /^[a-z][a-z0-9_]{1,63}$/,
      message: '角色标识由小写字母开头，可包含小写字母、数字和下划线',
      trigger: ['blur', 'input'],
    },
  ],
  name: [
    { required: true, message: '请输入角色名称', trigger: ['blur', 'input'] },
  ],
};

function openCreate() {
  isEdit.value = false;
  editingBuiltIn.value = false;
  copySourceId.value = null;
  formState.id = null;
  formState.code = '';
  formState.name = '';
  formState.description = '';
  formState.sort = 0;
  formState.status = 1;
  formVisible.value = true;
}

function openCopy(row: SystemRoleApi.Role) {
  openCreate();
  copySourceId.value = row.id;
  formState.code = `${row.code}_copy`;
  formState.name = `${row.name} 副本`;
  formState.description = `复制自 ${row.code}`;
  formState.sort = row.sort;
  formState.status = row.status;
}

function openEdit(row: SystemRoleApi.Role) {
  isEdit.value = true;
  editingBuiltIn.value = row.builtIn;
  copySourceId.value = null;
  formState.id = row.id;
  formState.code = row.code;
  formState.name = row.name;
  formState.description = row.description;
  formState.sort = row.sort;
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
    const payload = {
      code: formState.code,
      description: formState.description,
      name: formState.name,
      sort: formState.sort,
      status: formState.status,
    };
    if (isEdit.value && formState.id) {
      await updateRoleApi(formState.id, payload);
      message.success('角色已更新');
    } else if (copySourceId.value) {
      await copyRoleApi(copySourceId.value, payload);
      message.success('角色已复制');
    } else {
      await createRoleApi(payload);
      message.success('角色创建成功');
    }
    formVisible.value = false;
    await loadData();
  } catch (error) {
    // 超时/断网时请求可能已经提交：关闭编辑器并重新查询，避免用户
    // 看到“失败但弹窗还在”而再点一次，造出重复的角色编码。
    if (isOutcomeUnknown(error)) {
      formVisible.value = false;
      await loadData();
    }
  } finally {
    submitting.value = false;
  }
}

/** 正在删除的角色；期间删除按钮显示 loading 并禁用，避免重复提交。 */
const deleteLoadingId = ref<null | number>(null);

async function handleDelete(row: SystemRoleApi.Role) {
  const confirmed = await confirmAction({
    cancelText: '取消',
    confirmText: '删除',
    content: `删除角色「${row.name}」后，持有该角色的账号会立即失去其附带权限，已配置的菜单授权也会一并移除，且无法恢复。`,
    title: '删除角色',
  });
  if (!confirmed) {
    return;
  }

  deleteLoadingId.value = row.id;
  try {
    await deleteRoleApi(row.id);
    message.success('角色已删除');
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

/* ------------------------------- 分配权限 ------------------------------- */

const menuDrawerVisible = ref(false);
const menuSubmitting = ref(false);
const menuTree = ref<SystemMenuApi.Menu[]>([]);
const selectedMenuIds = ref<number[]>([]);
const assignTarget = ref<null | SystemRoleApi.Role>(null);
/** 正在拉取授权数据的角色；期间其余入口禁用，避免叠加请求，序号仍是最终防线。 */
const assignLoadingId = ref<null | number>(null);
/** 授权抽屉的请求序号：只有最后一次请求的结果允许落地。 */
const assignRequests = createLatestRequest();

function toTreeOptions(list: SystemMenuApi.Menu[]): TreeOption[] {
  return list.map((item) => ({
    key: item.id,
    label:
      item.type === 'button'
        ? `${item.title} (${item.permission})`
        : `${item.title} ${item.path || ''}`.trim(),
    children: item.children?.length ? toTreeOptions(item.children) : undefined,
  }));
}

/** 深度优先遍历菜单树，父节点先于子节点回调。 */
function walkMenus(
  nodes: SystemMenuApi.Menu[],
  visit: (node: SystemMenuApi.Menu, parent?: SystemMenuApi.Menu) => void,
  parent?: SystemMenuApi.Menu,
): void {
  for (const node of nodes) {
    visit(node, parent);
    walkMenus(node.children ?? [], visit, node);
  }
}

const menuTreeOptions = computed<TreeOption[]>(() =>
  toTreeOptions(menuTree.value),
);

const menuIndex = computed(() => {
  const byID = new Map<number, SystemMenuApi.Menu>();
  walkMenus(menuTree.value, (node) => byID.set(node.id, node));
  return byID;
});

const selectedNodeKey = ref<null | number>(null);
const selectedKeys = computed<Array<number | string>>({
  get: () => (selectedNodeKey.value === null ? [] : [selectedNodeKey.value]),
  set: (keys) => {
    const first = keys[0];
    selectedNodeKey.value = typeof first === 'number' ? first : null;
  },
});
const selectedNode = computed(() =>
  selectedNodeKey.value === null
    ? undefined
    : menuIndex.value.get(selectedNodeKey.value),
);

/** 勾选页面只代表“能进入”，动作权限必须单独勾按钮，因此这里不做级联。 */
function collectSubtree(node: SystemMenuApi.Menu): number[] {
  const ids: number[] = [];
  walkMenus([node], (item) => ids.push(item.id));
  return ids;
}

function toggleSubtree(checked: boolean) {
  const node = selectedNode.value;
  if (!node) {
    return;
  }
  const keys = new Set(selectedMenuIds.value);
  for (const id of collectSubtree(node)) {
    if (checked) {
      keys.add(id);
    } else {
      keys.delete(id);
    }
  }
  selectedMenuIds.value = [...keys];
}

/** 保存时补齐祖先节点，否则子菜单没有父级挂载，登录后不会出现在路由里。 */
function withAncestors(keys: number[]): number[] {
  const parentOf = new Map<number, number>();
  walkMenus(menuTree.value, (node, parent) => {
    if (parent) {
      parentOf.set(node.id, parent.id);
    }
  });

  const result = new Set(keys);
  for (const key of keys) {
    let parent = parentOf.get(key);
    while (parent !== undefined) {
      result.add(parent);
      parent = parentOf.get(parent);
    }
  }
  return [...result].toSorted((a, b) => a - b);
}

async function openAssignMenus(row: SystemRoleApi.Role) {
  const isLatest = assignRequests.begin();
  assignLoadingId.value = row.id;
  try {
    // 一次请求拿齐：完整菜单树 + 该角色已勾选项。
    const { checkedKeys, menus } = await getRoleMenusApi(row.id);
    if (!isLatest()) {
      // 期间的点击已经换了目标，这份结果属于旧目标，丢掉。
      return;
    }
    // 目标、树、勾选项必须同一时刻写入：分开写就会留下「标题是 B、树是 A」的
    // 半成品，保存时把 A 的授权覆盖到 B 上。
    assignTarget.value = row;
    menuTree.value = menus;
    selectedMenuIds.value = [...checkedKeys];
    selectedNodeKey.value = null;
    menuDrawerVisible.value = true;
  } catch {
    // 失败提示由 request.ts 的全局错误拦截器统一展示，这里只负责别写坏状态。
  } finally {
    if (isLatest() || assignLoadingId.value === row.id) {
      assignLoadingId.value = null;
    }
  }
}

async function handleAssignMenus() {
  if (!assignTarget.value) {
    return;
  }
  menuSubmitting.value = true;
  try {
    await assignRoleMenusApi(
      assignTarget.value.id,
      withAncestors(selectedMenuIds.value),
    );
    message.success('权限已保存');
    menuDrawerVisible.value = false;
  } finally {
    menuSubmitting.value = false;
  }
}

/* -------------------------------- 表格列 -------------------------------- */

const columns = computed<DataTableColumns<SystemRoleApi.Role>>(() => {
  const result: DataTableColumns<SystemRoleApi.Role> = [
    { key: 'id', title: 'ID', width: 70 },
    {
      key: 'code',
      title: '角色标识',
      minWidth: 180,
      render: (row) =>
        row.builtIn
          ? h(
              NSpace,
              { align: 'center', size: 4 },
              {
                default: () => [
                  h('span', row.code),
                  h(
                    NTag,
                    { size: 'small', type: 'info' },
                    { default: () => '内置' },
                  ),
                ],
              },
            )
          : row.code,
    },
    { key: 'name', title: '角色名称', minWidth: 140 },
    { key: 'description', title: '描述', minWidth: 180 },
    { key: 'sort', title: '排序', width: 80 },
    {
      key: 'userCount',
      title: '用户数',
      width: 90,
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
  ];

  if (canOperateRole.value) {
    result.push({
      key: 'actions',
      title: '操作',
      width: 300,
      render: (row) =>
        h(
          NSpace,
          { size: 4 },
          {
            default: () => [
              canUpdateRole.value &&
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
              canAssignRole.value &&
                h(
                  NButton,
                  {
                    disabled:
                      assignLoadingId.value !== null &&
                      assignLoadingId.value !== row.id,
                    loading: assignLoadingId.value === row.id,
                    size: 'small',
                    text: true,
                    onClick: () => openAssignMenus(row),
                  },
                  { default: () => '分配权限' },
                ),
              canCopyRole.value &&
                h(
                  NButton,
                  { size: 'small', text: true, onClick: () => openCopy(row) },
                  { default: () => '复制' },
                ),
              canDeleteRole.value &&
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
    });
  }

  return result;
});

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

onMounted(loadData);
</script>

<template>
  <Page description="维护角色及其可见菜单、可操作按钮" title="角色管理">
    <NCard size="small">
      <template #header>
        <NSpace>
          <NInput
            v-model:value="query.keyword"
            clearable
            placeholder="角色标识 / 名称"
            style="width: 200px"
            @keyup.enter="handleSearch"
          />
          <NSelect
            v-model:value="query.status"
            clearable
            :options="statusOptions"
            placeholder="状态"
            style="width: 120px"
          />
          <NButton type="primary" @click="handleSearch">查询</NButton>
          <NButton @click="handleReset">重置</NButton>
        </NSpace>
      </template>
      <template #header-extra>
        <NButton v-if="canCreateRole" type="primary" @click="openCreate">
          新增角色
        </NButton>
      </template>

      <NDataTable
        :columns="columns"
        :data="rows"
        :loading="loading"
        :pagination="pagination"
        :remote="true"
        :row-key="(row: SystemRoleApi.Role) => row.id"
        :scroll-x="1000"
      />
    </NCard>

    <NModal
      v-model:show="formVisible"
      :title="isEdit ? '编辑角色' : copySourceId ? '复制角色' : '新增角色'"
      preset="card"
      style="width: 520px"
    >
      <NForm
        ref="formRef"
        :model="formState"
        :rules="rules"
        label-placement="left"
        label-width="90"
      >
        <NFormItem label="角色标识" path="code">
          <NInput
            v-model:value="formState.code"
            :disabled="isEdit"
            placeholder="例如 system_admin"
          />
        </NFormItem>
        <NFormItem label="角色名称" path="name">
          <NInput
            v-model:value="formState.name"
            placeholder="例如 系统管理员"
          />
        </NFormItem>
        <NFormItem label="排序" path="sort">
          <NInputNumber v-model:value="formState.sort" :min="0" />
        </NFormItem>
        <NFormItem label="状态" path="status">
          <NSelect
            v-model:value="formState.status"
            :disabled="isEdit && editingBuiltIn"
            :options="statusOptions"
          />
        </NFormItem>
        <NFormItem label="描述" path="description">
          <NInput
            v-model:value="formState.description"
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

    <NDrawer v-model:show="menuDrawerVisible" :width="460">
      <NDrawerContent
        :title="`分配权限 - ${assignTarget?.name ?? ''}`"
        closable
      >
        <NAlert :show-icon="false" type="info">
          勾选页面只代表可以进入；新增、编辑、删除等动作需要单独勾选按钮节点，两者互不联动。
        </NAlert>
        <NSpace align="center" class="py-3">
          <span class="text-xs text-gray-500">
            当前节点：{{ selectedNode?.title ?? '未选择（点击树节点后操作）' }}
          </span>
          <NButton
            :disabled="!selectedNode"
            size="tiny"
            @click="toggleSubtree(true)"
          >
            全选本节点
          </NButton>
          <NButton
            :disabled="!selectedNode"
            size="tiny"
            @click="toggleSubtree(false)"
          >
            清空本节点
          </NButton>
        </NSpace>
        <NTree
          v-model:checked-keys="selectedMenuIds"
          v-model:selected-keys="selectedKeys"
          :data="menuTreeOptions"
          check-strictly
          checkable
          default-expand-all
          selectable
        />
        <template #footer>
          <NSpace justify="end">
            <NButton @click="menuDrawerVisible = false">取消</NButton>
            <NButton
              :loading="menuSubmitting"
              type="primary"
              @click="handleAssignMenus"
            >
              保存
            </NButton>
          </NSpace>
        </template>
      </NDrawerContent>
    </NDrawer>
  </Page>
</template>
