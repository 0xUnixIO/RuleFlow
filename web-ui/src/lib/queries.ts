import type { QueryClient } from "@tanstack/react-query";

/**
 * 订阅和节点的数据互相关联：订阅卡片上的节点数和协议标签来自节点列表，节点页、概览页也有节点统计。
 * 新建、同步、删除订阅或改动节点后统一刷新，避免要手动刷新页面才看得到。
 */
export function invalidateNodeData(qc: QueryClient) {
  return Promise.all([
    qc.invalidateQueries({ queryKey: ["subscriptions"] }),
    // 前缀匹配，同时覆盖概览页的 ["nodes", "stats"]
    qc.invalidateQueries({ queryKey: ["nodes"] }),
    qc.invalidateQueries({ queryKey: ["nodeStats"] }),
  ]);
}
