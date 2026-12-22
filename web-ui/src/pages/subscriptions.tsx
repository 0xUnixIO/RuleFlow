import { useState, useCallback } from "react";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { get, post, put, del } from "@/lib/api";
import type { Subscription, Node } from "@/types";
import { toast } from "sonner";
import { cn } from "@/lib/utils";
import { Button } from "@/components/ui/button";
import { Card, CardAction, CardContent, CardDescription, CardFooter, CardHeader, CardTitle } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Input } from "@/components/ui/input";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { ButtonGroup } from "@/components/ui/button-group";
import { Field, FieldContent, FieldDescription, FieldGroup, FieldLabel, FieldLegend, FieldSeparator, FieldSet } from "@/components/ui/field";
import { Spinner } from "@/components/ui/spinner";
import { Page, PageHeader } from "@/components/layout/page-header";
import { EmptyState } from "@/components/shared/empty-state";
import { Textarea } from "@/components/ui/textarea";
import { Switch } from "@/components/ui/switch";
import { Checkbox } from "@/components/ui/checkbox";
import { Skeleton } from "@/components/ui/skeleton";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible";
import { ConfirmDeleteDialog } from "@/components/shared/confirm-delete-dialog";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogFooter,
} from "@/components/ui/dialog";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { ExpiryInfo } from "@/components/shared/expiry-info";
import { TrafficBar } from "@/components/shared/traffic-bar";
import { NODE_PROTOCOLS } from "@/lib/options";
import {
  Plus,
  RefreshCw,
  Pencil,
  Trash2,
  AlertCircle,
  Server,
  Clock,
  ChevronDown,
  Filter,
  Rss,
} from "lucide-react";

// ---------------------------------------------------------------------------
// Constants
// ---------------------------------------------------------------------------

const INTERVALS = [
  { label: "5 分钟", value: "300" },
  { label: "10 分钟", value: "600" },
  { label: "30 分钟", value: "1800" },
  { label: "1 小时", value: "3600" },
  { label: "2 小时", value: "7200" },
  { label: "6 小时", value: "21600" },
  { label: "12 小时", value: "43200" },
  { label: "24 小时", value: "86400" },
];


const PROTOCOL_COLORS: Record<string, string> = {
  vless: "bg-indigo-500/20 text-indigo-400",
  ss: "bg-emerald-500/20 text-emerald-400",
  ssr: "bg-teal-500/20 text-teal-400",
  wireguard: "bg-orange-500/20 text-orange-400",
  tailscale: "bg-sky-500/20 text-sky-400",
  nyx: "bg-violet-500/20 text-violet-400",
  tsubasa: "bg-cyan-500/20 text-cyan-400",
  hysteria: "bg-pink-500/20 text-pink-400",
  hysteria2: "bg-rose-500/20 text-rose-400",
  tuic: "bg-amber-500/20 text-amber-400",
};

// ---------------------------------------------------------------------------
// Form type
// ---------------------------------------------------------------------------

interface SubscriptionForm {
  name: string;
  url: string;
  enabled: boolean;
  auto_refresh: boolean;
  refresh_interval: number;
  description: string;
  disable_name_prefix: boolean;
  filter_rules: {
    exclude_keywords: string[];
    exclude_regex: string;
    include_protocols: string[];
  };
}

const EMPTY_FORM: SubscriptionForm = {
  name: "",
  url: "",
  enabled: true,
  auto_refresh: true,
  refresh_interval: 3600,
  description: "",
  disable_name_prefix: false,
  filter_rules: {
    exclude_keywords: [],
    exclude_regex: "",
    include_protocols: [],
  },
};

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

function relativeTime(iso: string | null): string {
  if (!iso) return "从未";
  const diff = Date.now() - new Date(iso).getTime();
  const seconds = Math.floor(diff / 1000);
  if (seconds < 60) return "刚刚";
  const minutes = Math.floor(seconds / 60);
  if (minutes < 60) return `${minutes} 分钟前`;
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return `${hours} 小时前`;
  const days = Math.floor(hours / 24);
  return `${days} 天前`;
}

function protocolPillClass(proto: string): string {
  return PROTOCOL_COLORS[proto.toLowerCase()] ?? "bg-muted text-muted-foreground";
}

// ---------------------------------------------------------------------------
// Sub-components
// ---------------------------------------------------------------------------

function CardSkeleton() {
  return <Skeleton className="h-56 rounded-xl" />;
}

function ProtocolPills({ nodes }: { nodes: Node[] }) {
  if (nodes.length === 0) return null;

  const counts: Record<string, number> = {};
  for (const n of nodes) {
    counts[n.protocol] = (counts[n.protocol] ?? 0) + 1;
  }

  const sorted = Object.entries(counts).sort(([, a], [, b]) => b - a);

  return (
    <div className="flex flex-wrap gap-1">
      {sorted.map(([proto, count]) => (
        <Badge key={proto} variant="outline" className={cn("border-transparent", protocolPillClass(proto))}>
          {proto}
          <span className="opacity-70">{count}</span>
        </Badge>
      ))}
    </div>
  );
}

function SubscriptionCard({
  sub,
  nodes,
  onEdit,
  onSync,
  onDelete,
  syncing,
}: {
  sub: Subscription;
  nodes: Node[];
  onEdit: () => void;
  onSync: () => void;
  onDelete: () => void;
  syncing: boolean;
}) {
  return (
    <Card>
      <CardHeader>
        <CardTitle className="truncate">{sub.name}</CardTitle>
        <CardDescription className="truncate" title={sub.url}>{sub.url}</CardDescription>
        <CardAction>
          <Badge variant={sub.enabled ? "default" : "secondary"}>{sub.enabled ? "启用" : "禁用"}</Badge>
        </CardAction>
      </CardHeader>
      <CardContent className="flex flex-col gap-3">
        {sub.last_fetch_error && (
          <Alert variant="destructive">
            <AlertCircle />
            <AlertDescription className="line-clamp-2 break-all">{sub.last_fetch_error}</AlertDescription>
          </Alert>
        )}

        <div className="flex items-center gap-4 text-xs text-muted-foreground">
          <span className="flex items-center gap-1">
            <Server className="size-3" />
            {sub.node_count} 个节点
          </span>
          <span className="flex items-center gap-1">
            <Clock className="size-3" />
            {relativeTime(sub.last_fetched_at)}
          </span>
        </div>

        <TrafficBar sub={sub} />
        <ExpiryInfo sub={sub} />
        <ProtocolPills nodes={nodes} />
      </CardContent>
      <CardFooter className="mt-auto">
        <ButtonGroup>
          <Button variant="outline" size="sm" onClick={onEdit}>
            <Pencil data-icon="inline-start" /> 编辑
          </Button>
          <Button variant="outline" size="sm" onClick={onSync} disabled={syncing}>
            {syncing ? <Spinner data-icon="inline-start" /> : <RefreshCw data-icon="inline-start" />} 同步
          </Button>
          <Button variant="outline" size="sm" className="text-destructive hover:text-destructive" onClick={onDelete}>
            <Trash2 data-icon="inline-start" /> 删除
          </Button>
        </ButtonGroup>
      </CardFooter>
    </Card>
  );
}

// ---------------------------------------------------------------------------
// Page
// ---------------------------------------------------------------------------

export default function SubscriptionsPage() {
  const queryClient = useQueryClient();

  // ---- State ----
  const [dialogOpen, setDialogOpen] = useState(false);
  const [editId, setEditId] = useState<number | null>(null);
  const [form, setForm] = useState<SubscriptionForm>(EMPTY_FORM);
  const [excludeKeywordsText, setExcludeKeywordsText] = useState("");
  const [filtersOpen, setFiltersOpen] = useState(false);
  const [deleteTarget, setDeleteTarget] = useState<Subscription | null>(null);
  const [syncingId, setSyncingId] = useState<number | null>(null);

  // ---- Queries ----
  const { data: subscriptions, isLoading } = useQuery({
    queryKey: ["subscriptions"],
    queryFn: () => get<Subscription[]>("/api/subscriptions"),
  });

  const { data: allNodes } = useQuery({
    queryKey: ["nodes"],
    queryFn: () => get<Node[]>("/api/nodes"),
  });

  // Build a map: subscription source_id → nodes
  const nodesBySource = allNodes
    ? allNodes.reduce<Record<number, Node[]>>((acc, node) => {
        if (node.source_id != null) {
          (acc[node.source_id] ??= []).push(node);
        }
        return acc;
      }, {})
    : {};

  // ---- Mutations ----
  const saveMutation = useMutation({
    mutationFn: (data: SubscriptionForm) =>
      editId
        ? put(`/api/subscriptions/${editId}`, data)
        : post("/api/subscriptions", data),
    onSuccess: () => {
      toast.success(editId ? "订阅已更新" : "订阅已创建");
      queryClient.invalidateQueries({ queryKey: ["subscriptions"] });
      setDialogOpen(false);
    },
    onError: (err: Error) => toast.error(err.message),
  });

  const deleteMutation = useMutation({
    mutationFn: (id: number) => del(`/api/subscriptions/${id}`),
    onSuccess: () => {
      toast.success("订阅已删除");
      queryClient.invalidateQueries({ queryKey: ["subscriptions"] });
      setDeleteTarget(null);
    },
    onError: (err: Error) => toast.error(err.message),
  });

  const syncAllMutation = useMutation({
    mutationFn: () => post("/api/subscriptions/sync"),
    onSuccess: () => {
      toast.success("全量同步已触发");
      queryClient.invalidateQueries({ queryKey: ["subscriptions"] });
    },
    onError: (err: Error) => toast.error(err.message),
  });

  // ---- Handlers ----
  const openCreate = useCallback(() => {
    setEditId(null);
    setForm(EMPTY_FORM);
    setExcludeKeywordsText("");
    setFiltersOpen(false);
    setDialogOpen(true);
  }, []);

  const openEdit = useCallback((sub: Subscription) => {
    setEditId(sub.id);
    const kw = sub.filter_rules?.exclude_keywords ?? [];
    setForm({
      name: sub.name,
      url: sub.url,
      enabled: sub.enabled,
      auto_refresh: sub.auto_refresh,
      refresh_interval: sub.refresh_interval,
      description: sub.description,
      disable_name_prefix: sub.disable_name_prefix,
      filter_rules: {
        exclude_keywords: kw,
        exclude_regex: sub.filter_rules?.exclude_regex ?? "",
        include_protocols: sub.filter_rules?.include_protocols ?? [],
      },
    });
    setExcludeKeywordsText(kw.join(", "));
    setFiltersOpen(kw.length > 0 || !!sub.filter_rules?.exclude_regex || (sub.filter_rules?.include_protocols?.length ?? 0) > 0);
    setDialogOpen(true);
  }, []);

  const handleSync = useCallback(
    async (id: number) => {
      setSyncingId(id);
      try {
        await post(`/api/subscriptions/${id}/sync`);
        toast.success("同步已触发");
        queryClient.invalidateQueries({ queryKey: ["subscriptions"] });
      } catch (err: unknown) {
        toast.error(err instanceof Error ? err.message : "同步失败");
      } finally {
        setSyncingId(null);
      }
    },
    [queryClient],
  );

  const handleSave = useCallback(() => {
    const payload: SubscriptionForm = {
      ...form,
      filter_rules: {
        ...form.filter_rules,
        exclude_keywords: excludeKeywordsText
          .split(",")
          .map((s) => s.trim())
          .filter(Boolean),
      },
    };
    saveMutation.mutate(payload);
  }, [form, excludeKeywordsText, saveMutation]);

  const toggleProtocol = useCallback((proto: string) => {
    setForm((prev) => {
      const current = prev.filter_rules.include_protocols;
      const next = current.includes(proto)
        ? current.filter((p) => p !== proto)
        : [...current, proto];
      return {
        ...prev,
        filter_rules: { ...prev.filter_rules, include_protocols: next },
      };
    });
  }, []);

  const updateField = useCallback(
    <K extends keyof SubscriptionForm>(key: K, value: SubscriptionForm[K]) => {
      setForm((prev) => ({ ...prev, [key]: value }));
    },
    [],
  );

  // ---- Render ----
  return (
    <Page>
      <PageHeader
        title="订阅源"
        description="机场订阅链接，按间隔自动同步节点"
        actions={
          <>
            <Button variant="outline" size="sm" onClick={() => syncAllMutation.mutate()} disabled={syncAllMutation.isPending}>
              {syncAllMutation.isPending ? <Spinner data-icon="inline-start" /> : <RefreshCw data-icon="inline-start" />}
              全量同步
            </Button>
            <Button size="sm" onClick={openCreate}>
              <Plus data-icon="inline-start" /> 新建订阅
            </Button>
          </>
        }
      />

      {/* List */}
      {isLoading ? (
        <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
          {Array.from({ length: 3 }).map((_, i) => (
            <CardSkeleton key={i} />
          ))}
        </div>
      ) : !subscriptions?.length ? (
        <EmptyState icon={Rss} title="暂无订阅" description="添加第一个订阅源，节点会自动同步到节点页。">
          <Button size="sm" onClick={openCreate}><Plus data-icon="inline-start" /> 新建订阅</Button>
        </EmptyState>
      ) : (
        <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
          {subscriptions.map((sub) => (
            <SubscriptionCard
              key={sub.id}
              sub={sub}
              nodes={nodesBySource[sub.id] ?? []}
              onEdit={() => openEdit(sub)}
              onSync={() => handleSync(sub.id)}
              onDelete={() => setDeleteTarget(sub)}
              syncing={syncingId === sub.id}
            />
          ))}
        </div>
      )}

      {/* Create / Edit Dialog */}
      <Dialog open={dialogOpen} onOpenChange={setDialogOpen}>
        <DialogContent className="sm:max-w-lg">
          <DialogHeader>
            <DialogTitle>{editId ? "编辑订阅" : "新建订阅"}</DialogTitle>
            <DialogDescription>{editId ? "修改订阅配置。" : "添加新的代理订阅源。"}</DialogDescription>
          </DialogHeader>

          <FieldGroup className="-mx-3 max-h-[60vh] overflow-x-hidden overflow-y-auto px-3 pb-1">
            <Field>
              <FieldLabel htmlFor="sub-name">名称</FieldLabel>
              <Input id="sub-name" placeholder="我的订阅" value={form.name} onChange={(e) => updateField("name", e.target.value)} />
            </Field>

            <Field>
              <FieldLabel htmlFor="sub-url">URL</FieldLabel>
              <Input id="sub-url" placeholder="https://example.com/sub?token=..." value={form.url} onChange={(e) => updateField("url", e.target.value)} />
            </Field>

            <Field orientation="horizontal">
              <FieldContent>
                <FieldLabel htmlFor="sub-auto-refresh">自动刷新</FieldLabel>
                <FieldDescription>按间隔重新拉取订阅并更新节点。</FieldDescription>
              </FieldContent>
              <Switch id="sub-auto-refresh" checked={form.auto_refresh} onCheckedChange={(v) => updateField("auto_refresh", v)} />
            </Field>
            {form.auto_refresh && (
              <Field>
                <FieldLabel htmlFor="sub-interval">刷新间隔</FieldLabel>
                <Select items={INTERVALS} value={String(form.refresh_interval)} onValueChange={(v) => v && updateField("refresh_interval", Number(v))}>
                  <SelectTrigger id="sub-interval" className="w-full"><SelectValue /></SelectTrigger>
                  <SelectContent>
                    {INTERVALS.map((i) => <SelectItem key={i.value} value={i.value}>{i.label}</SelectItem>)}
                  </SelectContent>
                </Select>
              </Field>
            )}

            <FieldSeparator />

            {/* Filter Rules (collapsible) */}
            <Collapsible open={filtersOpen} onOpenChange={setFiltersOpen}>
              <CollapsibleTrigger render={<Button variant="ghost" size="sm" className="w-full justify-start px-0 hover:bg-transparent" />}>
                <Filter data-icon="inline-start" className="text-muted-foreground" />
                过滤规则
                <ChevronDown data-icon="inline-end" className={cn("ml-auto text-muted-foreground transition-transform", filtersOpen && "rotate-180")} />
              </CollapsibleTrigger>

              <CollapsibleContent>
                <FieldGroup className="mt-3 rounded-lg border bg-muted/30 p-3">
                  <Field>
                    <FieldLabel htmlFor="sub-excl-kw">排除关键词</FieldLabel>
                    <Textarea id="sub-excl-kw" placeholder="关键词1, 关键词2, ..." value={excludeKeywordsText} onChange={(e) => setExcludeKeywordsText(e.target.value)} rows={2} />
                    <FieldDescription>逗号分隔。名称包含这些关键词的节点将被排除。</FieldDescription>
                  </Field>

                  <Field>
                    <FieldLabel htmlFor="sub-excl-regex">排除正则</FieldLabel>
                    <Input
                      id="sub-excl-regex"
                      placeholder="例如：.*expired.*"
                      value={form.filter_rules.exclude_regex}
                      onChange={(e) =>
                        setForm((prev) => ({ ...prev, filter_rules: { ...prev.filter_rules, exclude_regex: e.target.value } }))
                      }
                    />
                  </Field>

                  <FieldSet>
                    <FieldLegend variant="label">包含协议</FieldLegend>
                    <FieldDescription>全不选则包含所有协议。</FieldDescription>
                    <FieldGroup data-slot="checkbox-group" className="grid grid-cols-3 gap-3">
                      {NODE_PROTOCOLS.map((proto) => (
                        <Field key={proto} orientation="horizontal">
                          <Checkbox
                            id={`sub-proto-${proto}`}
                            checked={form.filter_rules.include_protocols.includes(proto)}
                            onCheckedChange={() => toggleProtocol(proto)}
                          />
                          <FieldLabel htmlFor={`sub-proto-${proto}`} className="font-normal">{proto}</FieldLabel>
                        </Field>
                      ))}
                    </FieldGroup>
                  </FieldSet>
                </FieldGroup>
              </CollapsibleContent>
            </Collapsible>

            <FieldSeparator />

            <Field>
              <FieldLabel htmlFor="sub-desc">描述</FieldLabel>
              <Textarea id="sub-desc" placeholder="可选备注…" value={form.description} onChange={(e) => updateField("description", e.target.value)} rows={2} />
            </Field>

            <Field orientation="horizontal">
              <FieldContent>
                <FieldLabel htmlFor="sub-prefix">禁用名称前缀</FieldLabel>
                <FieldDescription>不在节点名称前添加订阅名称。</FieldDescription>
              </FieldContent>
              <Switch id="sub-prefix" checked={form.disable_name_prefix} onCheckedChange={(v) => updateField("disable_name_prefix", v)} />
            </Field>
          </FieldGroup>

          <DialogFooter>
            <Button variant="outline" onClick={() => setDialogOpen(false)}>取消</Button>
            <Button onClick={handleSave} disabled={saveMutation.isPending || !form.name || !form.url}>
              {saveMutation.isPending && <Spinner data-icon="inline-start" />}
              {editId ? "保存修改" : "创建"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <ConfirmDeleteDialog
        open={deleteTarget !== null}
        title="删除订阅"
        description={
          <>
            确定要删除 <span className="font-semibold text-foreground">{deleteTarget?.name}</span>{" "}
            吗？此操作不可撤销，所有关联节点也将被移除。
          </>
        }
        pending={deleteMutation.isPending}
        onCancel={() => setDeleteTarget(null)}
        onConfirm={() => deleteTarget && deleteMutation.mutate(deleteTarget.id)}
      />
    </Page>
  );
}
