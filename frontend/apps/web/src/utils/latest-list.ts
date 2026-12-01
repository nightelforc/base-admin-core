import type { Ref } from 'vue';

import { ref } from 'vue';

import { createLatestRequest } from './latest-request';

export interface PageResult<T> {
  list: T[];
  total: number;
}

export interface LatestList<T> {
  /** 是否正在加载（只有最新一次请求能改写它）。 */
  loading: Ref<boolean>;
  /** 重新拉取当前筛选条件下的当前页。 */
  reload: () => Promise<void>;
  rows: Ref<T[]>;
  total: Ref<number>;
}

/**
 * 分页列表的加载器。
 *
 * 筛选条件与页码是同步写入的，列表数据却是异步回来的：连续查询或翻页时，
 * 先发的请求可能后到，把旧条件的行写进新条件的界面，还会提前关掉 loading。
 * 这里用单调序号保证只有最后一次请求能写入数据与 loading，两者一起更新。
 */
export function createLatestList<T>(
  fetcher: () => Promise<PageResult<T>>,
): LatestList<T> {
  const loading = ref(false);
  const rows = ref([]) as Ref<T[]>;
  const total = ref(0);
  const requests = createLatestRequest();

  async function reload() {
    const isLatest = requests.begin();
    loading.value = true;
    try {
      const result = await fetcher();
      if (!isLatest()) {
        // 条件已经换了，这份结果属于旧查询：既不写数据，也不碰 loading。
        return;
      }
      rows.value = result.list;
      total.value = result.total;
    } finally {
      if (isLatest()) {
        loading.value = false;
      }
    }
  }

  return { loading, reload, rows, total };
}
