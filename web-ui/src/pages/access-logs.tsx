import { useDeferredValue, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { get } from "@/lib/api";
import type { ConfigAccessLog, ConfigPolicy } from "@/types";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Skeleton } from "@/components/ui/skeleton";
import { Card } from "@/components/ui/card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { InputGroup, InputGroupAddon, InputGroupInput } from "@/components/ui/input-group";
import { Page, PageHeader } from "@/components/layout/page-header";
import { EmptyState } from "@/components/shared/empty-state";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { RefreshCw, ScrollText, Search } from "lucide-react";
import type { SelectOption } from "@/lib/options";

const SUCCESS_ITEMS: SelectOption[] = [
  { value: null, label: "全部状态" },
  { value: "true", label: "成功" },
  { value: "false", label: "失败" },
];

const CACHE_ITEMS: SelectOption[] = [
  { value: null, label: "全部 Cache" },
  { value: "true", label: "Cache 命中" },
  { value: "false", label: "Cache 未命中" },
];

function formatTime(d: string) {
  return new Date(d).toLocaleString("zh-CN", { hour12: false });
}

export default function AccessLogsPage() {
  const [filters, setFilters] = useState({ policy_id: "", success: "", cache_hit: "", keyword: "" });

  const { data: policies } = useQuery({ queryKey: ["configPolicies"], queryFn: () => get<ConfigPolicy[]>("/api/config-policies") });
  const policyItems: SelectOption[] = [
    { value: null, label: "全部策略" },
    ...(policies ?? []).map((p) => ({ value: String(p.id), label: p.name })),
  ];

  const queryParams = new URLSearchParams();
  if (filters.policy_id) queryParams.set("policy_id", filters.policy_id);
  if (filters.success) queryParams.set("success", filters.success);
  if (filters.cache_hit) queryParams.set("cache_hit", filters.cache_hit);

  const filtered = Boolean(filters.policy_id || filters.success || filters.cache_hit || filters.keyword);

  const { keyword, ...serverFilters } = filters;
  const { data: allLogs, isLoading, refetch } = useQuery({
    queryKey: ["accessLogs", serverFilters],
    queryFn: () => get<ConfigAccessLog[]>(`/api/config-access-logs?${queryParams.toString()}`),
    refetchInterval: 30000,
  });

  // 关键字在前端过滤：接口不支持关键字参数
  const deferredKeyword = useDeferredValue(keyword.trim().toLowerCase());
  const logs = deferredKeyword
    ? allLogs?.filter((log) =>
        [log.token, log.client_ip, log.user_agent, log.policy_name].some((v) => v?.toLowerCase().includes(deferredKeyword))
      )
    : allLogs;

  return (
    <Page>
      <PageHeader
        title="访问日志"
        description="订阅拉取记录，每 30 秒自动刷新"
        actions={<Button variant="outline" size="sm" onClick={() => refetch()}><RefreshCw data-icon="inline-start" /> 刷新</Button>}
      />

      <div className="flex flex-wrap gap-3">
        <Select items={policyItems} value={filters.policy_id || null} onValueChange={(v) => setFilters((f) => ({ ...f, policy_id: v ?? "" }))}>
          <SelectTrigger className="w-44"><SelectValue /></SelectTrigger>
          <SelectContent>
            {policyItems.map((o) => <SelectItem key={o.value ?? ""} value={o.value}>{o.label}</SelectItem>)}
          </SelectContent>
        </Select>
        <Select items={SUCCESS_ITEMS} value={filters.success || null} onValueChange={(v) => setFilters((f) => ({ ...f, success: v ?? "" }))}>
          <SelectTrigger className="w-32"><SelectValue /></SelectTrigger>
          <SelectContent>
            {SUCCESS_ITEMS.map((o) => <SelectItem key={o.value ?? ""} value={o.value}>{o.label}</SelectItem>)}
          </SelectContent>
        </Select>
        <Select items={CACHE_ITEMS} value={filters.cache_hit || null} onValueChange={(v) => setFilters((f) => ({ ...f, cache_hit: v ?? "" }))}>
          <SelectTrigger className="w-36"><SelectValue /></SelectTrigger>
          <SelectContent>
            {CACHE_ITEMS.map((o) => <SelectItem key={o.value ?? ""} value={o.value}>{o.label}</SelectItem>)}
          </SelectContent>
        </Select>
        <InputGroup className="w-56">
          <InputGroupAddon><Search /></InputGroupAddon>
          <InputGroupInput placeholder="搜索 Token、IP、UA…" value={filters.keyword} onChange={(e) => setFilters((f) => ({ ...f, keyword: e.target.value }))} />
        </InputGroup>
      </div>

      {isLoading ? (
        <Skeleton className="h-64 rounded-xl" />
      ) : !logs?.length ? (
        <EmptyState
          icon={ScrollText}
          title={filtered ? "没有匹配的日志" : "暂无日志"}
          description={filtered ? "换个筛选条件试试。" : "客户端拉取订阅后，这里会出现访问记录。"}
        />
      ) : (
        <Card className="overflow-hidden py-0">
            <Table containerClassName="max-h-[calc(100svh-280px)] overflow-y-auto">
              <TableHeader className="sticky top-0 z-10 bg-card">
                <TableRow>
                  <TableHead>时间</TableHead>
                  <TableHead>Token</TableHead>
                  <TableHead>IP</TableHead>
                  <TableHead>状态</TableHead>
                  <TableHead>Cache</TableHead>
                  <TableHead>节点数</TableHead>
                  <TableHead>User Agent</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {logs.map((log) => (
                  <TableRow key={log.id}>
                    <TableCell className="text-xs whitespace-nowrap">{formatTime(log.created_at)}</TableCell>
                    <TableCell className="font-mono text-xs max-w-[100px] truncate">{log.token}</TableCell>
                    <TableCell className="text-xs">{log.client_ip || "—"}</TableCell>
                    <TableCell>
                      <Badge variant={log.success ? "default" : "destructive"} className="text-xs">
                        {log.status_code}
                      </Badge>
                    </TableCell>
                    <TableCell>
                      {log.cache_hit ? (
                        <Badge variant="outline" className="text-xs text-emerald-500">HIT</Badge>
                      ) : (
                        <Badge variant="outline" className="text-xs">MISS</Badge>
                      )}
                    </TableCell>
                    <TableCell className="text-xs">{log.node_count ?? "—"}</TableCell>
                    <TableCell className="text-xs max-w-[200px] truncate text-muted-foreground">{log.user_agent}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
        </Card>
      )}
    </Page>
  );
}
