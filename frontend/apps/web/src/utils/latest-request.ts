/**
 * 只让最后一次发起的请求落地。
 *
 * 「先发请求、再按当前目标提交」的抽屉有一个经典竞态：目标 ID 是同步写入的，
 * 而它的数据是异步回来的。用户连点两个角色时，后点的先返回、先点的后返回，
 * 界面就会出现「标题是 B、授权树是 A」，此时保存会把 A 的授权覆盖到 B 上。
 *
 * 把「这还是最新一次请求吗」做成一次性判定后，目标与数据可以在同一个分支、
 * 同一个时刻写入，中间不再存在只写了一半的状态。
 */
export interface LatestRequest {
  /** 开始一次请求，返回「本次请求仍然有效」的判定函数。 */
  begin: () => () => boolean;
  /** 作废所有在途请求（例如组件卸载）。 */
  reset: () => void;
}

export function createLatestRequest(): LatestRequest {
  let latest = 0;

  return {
    begin() {
      latest += 1;
      const id = latest;

      return () => id === latest;
    },
    reset() {
      latest += 1;
    },
  };
}
