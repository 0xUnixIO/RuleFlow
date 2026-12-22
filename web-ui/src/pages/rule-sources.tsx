import { useState } from "react";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { get, post, put, del } from "@/lib/api";
import type { RuleSource } from "@/types";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Card, CardAction, CardContent, CardDescription, CardFooter, CardHeader, CardTitle } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Input } from "@/components/ui/input";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { ButtonGroup } from "@/components/ui/button-group";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { Field, FieldContent, FieldDescription, FieldGroup, FieldLabel } from "@/components/ui/field";
import { Spinner } from "@/components/ui/spinner";
import { Page, PageHeader } from "@/components/layout/page-header";
import { EmptyState } from "@/components/shared/empty-state";
import { Textarea } from "@/components/ui/textarea";
import { Switch } from "@/components/ui/switch";
import { Skeleton } from "@/components/ui/skeleton";
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogFooter } from "@/components/ui/dialog";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { ConfirmDeleteDialog } from "@/components/shared/confirm-delete-dialog";
import { Plus, Pencil, Trash2, RefreshCw, Copy, BookOpen, AlertCircle, ChevronDown } from "lucide-react";

const FORMATS: { value: string; label: string; example: string }[] = [
  {
    value: "surge",
    label: "经典规则 (Surge / Clash)",
    example: "DOMAIN-SUFFIX,google.com\nDOMAIN-KEYWORD,youtube\nIP-CIDR,1.1.1.1/32,no-resolve",
  },
  {
    value: "domain-list",
    label: "域名列表",
    example: "+.google.com\ngoogle.com\nfull:www.example.com",
  },
  {
    value: "ip-list",
    label: "IP 列表",
    example: "1.1.1.1/32\n8.8.8.0/24\n2001:db8::/32",
  },
];
const EXPORT_TARGETS = [
  { key: "sing-box", label: "Sing-Box" },
  { key: "surge", label: "Surge / Clash" },
] as const;
const INTERVALS = [
  { label: "30 分钟", value: "1800" },
  { label: "1 小时", value: "3600" },
  { label: "6 小时", value: "21600" },
  { label: "12 小时", value: "43200" },
  { label: "24 小时", value: "86400" },
];

const FORMAT_LABEL: Record<string, string> = {
  surge: "经典规则",
  "domain-list": "域名列表",
  "ip-list": "IP 列表",
};

const emptyForm = { name: "", description: "", url: "", raw_content: "", source_format: "surge", enabled: true, auto_refresh: false, refresh_interval: 3600 };

function timeAgo(d: string | null) {
  if (!d) return "从未";
  const ms = Date.now() - new Date(d).getTime();
  const m = Math.floor(ms / 60000);
  if (m < 1) return "刚刚";
  if (m < 60) return `${m} 分钟前`;
  const h = Math.floor(m / 60);
  if (h < 24) return `${h} 小时前`;
  return `${Math.floor(h / 24)} 天前`;
}

export default function RuleSourcesPage() {
  const qc = useQueryClient();
  const [dialogOpen, setDialogOpen] = useState(false);
  const [editId, setEditId] = useState<number | null>(null);
  const [form, setForm] = useState(emptyForm);
  const [sourceMode, setSourceMode] = useState<"url" | "manual">("url");
  const [deleteId, setDeleteId] = useState<number | null>(null);
  const [syncingId, setSyncingId] = useState<number | null>(null);

  const { data: sources, isLoading } = useQuery({
    queryKey: ["ruleSources"],
    queryFn: () => get<RuleSource[]>("/api/rule-sources"),
  });

  const saveMut = useMutation({
    mutationFn: (data: typeof form) =>
      editId ? put(`/api/rule-sources/${editId}`, data) : post("/api/rule-sources", data),
    onSuccess: () => {
      toast.success(editId ? "已更新" : "已创建");
      qc.invalidateQueries({ queryKey: ["ruleSources"] });
      setDialogOpen(false);
    },
    onError: (e: Error) => toast.error(e.message),
  });

  const deleteMut = useMutation({
    mutationFn: (id: number) => del(`/api/rule-sources/${id}`),
    onSuccess: () => {
      toast.success("已删除");
      qc.invalidateQueries({ queryKey: ["ruleSources"] });
      setDeleteId(null);
    },
    onError: (e: Error) => toast.error(e.message),
  });

  function openCreate() { setEditId(null); setForm(emptyForm); setSourceMode("url"); setDialogOpen(true); }
  function openEdit(s: RuleSource) {
    setEditId(s.id);
    setSourceMode(s.url ? "url" : "manual");
    setForm({ name: s.name, description: s.description, url: s.url, raw_content: s.raw_content || "", source_format: s.source_format, enabled: s.enabled, auto_refresh: s.auto_refresh, refresh_interval: s.refresh_interval });
    setDialogOpen(true);
  }

  async function handleSync(id: number) {
    setSyncingId(id);
    try {
      await post(`/api/rule-sources/${id}/sync`);
      toast.success("同步已触发");
      qc.invalidateQueries({ queryKey: ["ruleSources"] });
    } catch (e: unknown) { toast.error(e instanceof Error ? e.message : "同步失败"); }
    finally { setSyncingId(null); }
  }

  async function copyExportUrl(name: string, target: string, label: string) {
    const url = `${window.location.origin}/rulesets/${encodeURIComponent(name)}?target=${encodeURIComponent(target)}`;
    await navigator.clipboard.writeText(url);
    toast.success(`${label} 导出 URL 已复制`);
  }

  const formatMeta = FORMATS.find((f) => f.value === form.source_format);

  return (
    <Page>
      <PageHeader
        title="规则源"
        description="远程或手动维护的规则列表，模板里按名字引用"
        actions={<Button size="sm" onClick={openCreate}><Plus data-icon="inline-start" /> 新建</Button>}
      />

      {isLoading ? (
        <div className="grid gap-4 sm:grid-cols-2">{[1, 2].map((i) => <Skeleton key={i} className="h-48 rounded-xl" />)}</div>
      ) : !sources?.length ? (
        <EmptyState icon={BookOpen} title="暂无规则源" description="添加一个远程规则链接，或者手动维护一份规则列表。">
          <Button size="sm" onClick={openCreate}><Plus data-icon="inline-start" /> 新建规则源</Button>
        </EmptyState>
      ) : (
        <div className="grid gap-4 sm:grid-cols-2">
          {sources.map((s) => (
            <Card key={s.id}>
              <CardHeader>
                <CardTitle className="truncate">{s.name}</CardTitle>
                <CardDescription className="truncate">{s.url || "手动维护"}</CardDescription>
                <CardAction className="flex gap-1.5">
                  <Badge variant="outline">{FORMAT_LABEL[s.source_format] ?? s.source_format}</Badge>
                  <Badge variant={s.enabled ? "default" : "secondary"}>{s.enabled ? "启用" : "禁用"}</Badge>
                </CardAction>
              </CardHeader>
              <CardContent className="flex flex-col gap-3">
                {s.last_sync_error && (
                  <Alert variant="destructive">
                    <AlertCircle />
                    <AlertDescription className="line-clamp-2 break-all">{s.last_sync_error}</AlertDescription>
                  </Alert>
                )}
                <div className="flex items-center justify-between text-sm text-muted-foreground">
                  <span>{s.rule_count} 条规则</span>
                  <span>同步：{timeAgo(s.last_synced_at)}</span>
                </div>
              </CardContent>
              <CardFooter className="mt-auto">
                <ButtonGroup>
                  <Button variant="outline" size="sm" onClick={() => openEdit(s)}><Pencil data-icon="inline-start" /> 编辑</Button>
                  <Button variant="outline" size="sm" onClick={() => handleSync(s.id)} disabled={syncingId === s.id}>
                    {syncingId === s.id ? <Spinner data-icon="inline-start" /> : <RefreshCw data-icon="inline-start" />} 同步
                  </Button>
                  <DropdownMenu>
                    <DropdownMenuTrigger render={<Button variant="outline" size="sm" />}>
                      <Copy data-icon="inline-start" /> 导出链接 <ChevronDown data-icon="inline-end" />
                    </DropdownMenuTrigger>
                    <DropdownMenuContent className="w-auto">
                      {EXPORT_TARGETS.map((t) => (
                        <DropdownMenuItem key={t.key} onClick={() => copyExportUrl(s.name, t.key, t.label)}>
                          复制 {t.label} 链接
                        </DropdownMenuItem>
                      ))}
                    </DropdownMenuContent>
                  </DropdownMenu>
                  <Button variant="outline" size="sm" className="text-destructive hover:text-destructive" onClick={() => setDeleteId(s.id)}><Trash2 data-icon="inline-start" /> 删除</Button>
                </ButtonGroup>
              </CardFooter>
            </Card>
          ))}
        </div>
      )}

      <Dialog open={dialogOpen} onOpenChange={setDialogOpen}>
        <DialogContent className="sm:max-w-2xl max-h-[85vh] overflow-x-hidden overflow-y-auto">
          <DialogHeader><DialogTitle>{editId ? "编辑规则源" : "新建规则源"}</DialogTitle></DialogHeader>
          <FieldGroup>
            <Field>
              <FieldLabel htmlFor="rs-name">名称</FieldLabel>
              <Input id="rs-name" value={form.name} onChange={(e) => setForm((f) => ({ ...f, name: e.target.value }))} />
              <FieldDescription>模板里通过 <code>/rulesets/{form.name || "名称"}</code> 引用。</FieldDescription>
            </Field>

            {/* 来源模式切换 */}
            <Tabs
              value={sourceMode}
              onValueChange={(mode: "url" | "manual") => {
                setSourceMode(mode);
                setForm((f) => (mode === "url" ? { ...f, raw_content: "" } : { ...f, url: "", auto_refresh: false }));
              }}
            >
              <TabsList className="w-full">
                <TabsTrigger value="url">远程 URL</TabsTrigger>
                <TabsTrigger value="manual">手动维护</TabsTrigger>
              </TabsList>
            </Tabs>

            {sourceMode === "url" ? (
              <Field>
                <FieldLabel htmlFor="rs-url">URL</FieldLabel>
                <Input id="rs-url" value={form.url} onChange={(e) => setForm((f) => ({ ...f, url: e.target.value }))} placeholder="https://example.com/rules.txt" />
              </Field>
            ) : (
              <Field>
                <FieldLabel htmlFor="rs-content">规则内容</FieldLabel>
                <Textarea
                  id="rs-content"
                  value={form.raw_content}
                  onChange={(e) => setForm((f) => ({ ...f, raw_content: e.target.value }))}
                  rows={10}
                  className="min-h-[200px] font-mono text-xs"
                  placeholder="每行一条规则（支持 # 或 // 开头的注释行）"
                />
              </Field>
            )}
            <Field>
              <FieldLabel htmlFor="rs-format">格式</FieldLabel>
              <Select items={FORMATS} value={form.source_format} onValueChange={(v) => v && setForm((f) => ({ ...f, source_format: v }))}>
                <SelectTrigger id="rs-format" className="w-full"><SelectValue /></SelectTrigger>
                <SelectContent>{FORMATS.map((f) => <SelectItem key={f.value} value={f.value}>{f.label}</SelectItem>)}</SelectContent>
              </Select>
              {formatMeta && (
                <pre className="rounded-md bg-muted px-3 py-2 font-mono text-xs leading-relaxed text-muted-foreground">{formatMeta.example}</pre>
              )}
            </Field>
            <Field>
              <FieldLabel htmlFor="rs-desc">描述</FieldLabel>
              <Textarea id="rs-desc" value={form.description} onChange={(e) => setForm((f) => ({ ...f, description: e.target.value }))} rows={2} />
            </Field>
            <Field orientation="horizontal">
              <FieldContent>
                <FieldLabel htmlFor="rs-enabled">启用</FieldLabel>
                <FieldDescription>停用后生成配置时不再引用。</FieldDescription>
              </FieldContent>
              <Switch id="rs-enabled" checked={form.enabled} onCheckedChange={(v) => setForm((f) => ({ ...f, enabled: v }))} />
            </Field>
            {sourceMode === "url" && (
              <Field orientation="horizontal">
                <FieldContent>
                  <FieldLabel htmlFor="rs-auto">自动刷新</FieldLabel>
                  <FieldDescription>按间隔重新拉取远程规则。</FieldDescription>
                </FieldContent>
                <Switch id="rs-auto" checked={form.auto_refresh} onCheckedChange={(v) => setForm((f) => ({ ...f, auto_refresh: v }))} />
              </Field>
            )}
            {sourceMode === "url" && form.auto_refresh && (
              <Field>
                <FieldLabel htmlFor="rs-interval">刷新间隔</FieldLabel>
                <Select items={INTERVALS} value={String(form.refresh_interval)} onValueChange={(v) => v && setForm((f) => ({ ...f, refresh_interval: Number(v) }))}>
                  <SelectTrigger id="rs-interval" className="w-full"><SelectValue /></SelectTrigger>
                  <SelectContent>{INTERVALS.map((i) => <SelectItem key={i.value} value={i.value}>{i.label}</SelectItem>)}</SelectContent>
                </Select>
              </Field>
            )}
          </FieldGroup>
          <DialogFooter>
            <Button variant="outline" onClick={() => setDialogOpen(false)}>取消</Button>
            <Button onClick={() => saveMut.mutate(form)} disabled={saveMut.isPending}>
              {saveMut.isPending && <Spinner data-icon="inline-start" />}{editId ? "保存" : "创建"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <ConfirmDeleteDialog
        open={deleteId !== null}
        title="删除规则源"
        pending={deleteMut.isPending}
        onCancel={() => setDeleteId(null)}
        onConfirm={() => deleteId && deleteMut.mutate(deleteId)}
      />
    </Page>
  );
}
