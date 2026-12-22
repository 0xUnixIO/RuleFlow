import { useState, useMemo } from "react";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { get, post, put, del, patch } from "@/lib/api";
import type { Node, NodeStats } from "@/types";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Input } from "@/components/ui/input";
import { InputGroup, InputGroupAddon, InputGroupInput } from "@/components/ui/input-group";
import { ButtonGroup, ButtonGroupText } from "@/components/ui/button-group";
import { Field, FieldDescription, FieldGroup, FieldLabel } from "@/components/ui/field";
import { Spinner } from "@/components/ui/spinner";
import { Page, PageHeader } from "@/components/layout/page-header";
import { EmptyState } from "@/components/shared/empty-state";
import { Textarea } from "@/components/ui/textarea";
import { Switch } from "@/components/ui/switch";
import { Skeleton } from "@/components/ui/skeleton";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogFooter } from "@/components/ui/dialog";
import { ConfirmDeleteDialog } from "@/components/shared/confirm-delete-dialog";
import { NODE_PROTOCOLS, type SelectOption } from "@/lib/options";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Checkbox } from "@/components/ui/checkbox";
import { Plus, Trash2, Pencil, Upload, Copy, Search, Server, CheckSquare, XSquare } from "lucide-react";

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

const TAILSCALE_CONFIG_TEMPLATE = JSON.stringify({ "auth-key": "", "dns-server": "", "test-url": "" }, null, 2);


const ENABLED_FILTER_ITEMS: SelectOption[] = [
  { value: null, label: "全部状态" },
  { value: "true", label: "已启用" },
  { value: "false", label: "已禁用" },
];

export default function NodesPage() {
  const qc = useQueryClient();
  const [filter, setFilter] = useState({ protocol: "", enabled: "", search: "", source: "" });
  const [dialogOpen, setDialogOpen] = useState(false);
  const [importOpen, setImportOpen] = useState(false);
  const [editId, setEditId] = useState<number | null>(null);
  const [deleteId, setDeleteId] = useState<number | null>(null);
  const [selected, setSelected] = useState<Set<number>>(new Set());
  const [importText, setImportText] = useState("");
  const [form, setForm] = useState({ name: "", protocol: "vless", server: "", port: 443, config: "{}", enabled: true, tags: "" });

  const { data: nodes, isLoading } = useQuery({
    queryKey: ["nodes"],
    queryFn: () => get<Node[]>("/api/nodes"),
  });
  const { data: stats } = useQuery({
    queryKey: ["nodeStats"],
    queryFn: () => get<NodeStats>("/api/nodes/stats"),
  });

  const filtered = useMemo(() => {
    if (!nodes) return [];
    return nodes.filter((n) => {
      if (filter.protocol && n.protocol !== filter.protocol) return false;
      if (filter.enabled === "true" && !n.enabled) return false;
      if (filter.enabled === "false" && n.enabled) return false;
      if (filter.search && !n.name.toLowerCase().includes(filter.search.toLowerCase()) && !n.server.toLowerCase().includes(filter.search.toLowerCase())) return false;
      if (filter.source === "manual" && n.source_id !== null) return false;
      if (filter.source && filter.source !== "manual" && n.source_name !== filter.source) return false;
      return true;
    });
  }, [nodes, filter]);

  const protocols = useMemo(() => {
    if (!nodes) return [];
    return [...new Set(nodes.map((n) => n.protocol))].sort();
  }, [nodes]);

  const sources = useMemo(() => {
    if (!nodes) return [];
    return [...new Set(nodes.filter((n) => n.source_id !== null).map((n) => n.source_name))].sort();
  }, [nodes]);

  const protocolSelectOptions: SelectOption[] = useMemo(
    () => [{ value: null, label: "全部协议" }, ...protocols.map((p) => ({ value: p, label: p }))],
    [protocols],
  );

  const sourceSelectOptions: SelectOption[] = useMemo(
    () => [
      { value: null, label: "全部来源" },
      { value: "manual", label: "手动添加" },
      ...sources.map((s) => ({ value: s, label: s })),
    ],
    [sources],
  );

  const saveMut = useMutation({
    mutationFn: (data: Record<string, unknown>) =>
      editId ? put(`/api/nodes/${editId}`, data) : post("/api/nodes", data),
    onSuccess: () => {
      toast.success(editId ? "已更新" : "已创建");
      qc.invalidateQueries({ queryKey: ["nodes"] });
      qc.invalidateQueries({ queryKey: ["nodeStats"] });
      setDialogOpen(false);
    },
    onError: (e: Error) => toast.error(e.message),
  });

  const deleteMut = useMutation({
    mutationFn: (id: number) => del(`/api/nodes/${id}`),
    onSuccess: () => {
      toast.success("已删除");
      qc.invalidateQueries({ queryKey: ["nodes"] });
      qc.invalidateQueries({ queryKey: ["nodeStats"] });
      setDeleteId(null);
    },
    onError: (e: Error) => toast.error(e.message),
  });

  const importMut = useMutation({
    mutationFn: (links: string) => post("/api/nodes/import", { content: links }),
    onSuccess: () => {
      toast.success("节点导入成功");
      qc.invalidateQueries({ queryKey: ["nodes"] });
      qc.invalidateQueries({ queryKey: ["nodeStats"] });
      setImportOpen(false);
      setImportText("");
    },
    onError: (e: Error) => toast.error(e.message),
  });

  const batchMut = useMutation({
    mutationFn: (data: { action: string; ids: number[] }) => patch("/api/nodes/batch", data),
    onSuccess: () => {
      toast.success("批量操作完成");
      qc.invalidateQueries({ queryKey: ["nodes"] });
      qc.invalidateQueries({ queryKey: ["nodeStats"] });
      setSelected(new Set());
    },
    onError: (e: Error) => toast.error(e.message),
  });

  function openCreate() {
    setEditId(null);
    setForm({ name: "", protocol: "vless", server: "", port: 443, config: "{}", enabled: true, tags: "" });
    setDialogOpen(true);
  }

  function openEdit(node: Node) {
    setEditId(node.id);
    setForm({
      name: node.name, protocol: node.protocol, server: node.server, port: node.port,
      config: JSON.stringify(node.config || {}, null, 2), enabled: node.enabled,
      tags: (node.tags || []).join(", "),
    });
    setDialogOpen(true);
  }

  function handleSave() {
    let cfg = {};
    try { cfg = JSON.parse(form.config); } catch { toast.error("JSON 配置格式无效"); return; }
    saveMut.mutate({
      name: form.name, protocol: form.protocol, server: form.server, port: form.port,
      config: cfg, enabled: form.enabled,
      tags: form.tags.split(",").map((s) => s.trim()).filter(Boolean),
    });
  }

  function toggleSelect(id: number) {
    setSelected((s) => {
      const n = new Set(s);
      if (n.has(id)) n.delete(id);
      else n.add(id);
      return n;
    });
  }

  function toggleAll() {
    if (selected.size === filtered.length) setSelected(new Set());
    else setSelected(new Set(filtered.map((n) => n.id)));
  }

  async function copyShareUrl(id: number) {
    try {
      const data = await get<{ share_url: string }>(`/api/nodes/${id}/share`);
      await navigator.clipboard.writeText(data.share_url);
      toast.success("分享链接已复制");
    } catch (e: unknown) {
      toast.error(e instanceof Error ? e.message : "操作失败");
    }
  }

  const hasFilter = Boolean(filter.search || filter.protocol || filter.enabled || filter.source);

  return (
    <Page>
      <PageHeader
        title="节点"
        description="订阅源同步来的节点和手动添加的节点"
        actions={
          <>
            <Button variant="outline" size="sm" onClick={() => setImportOpen(true)}><Upload data-icon="inline-start" /> 导入</Button>
            <Button size="sm" onClick={openCreate}><Plus data-icon="inline-start" /> 新建</Button>
          </>
        }
      />

      {/* Stats bar */}
      {stats && (
        <div className="flex flex-wrap gap-2">
          <Badge variant="outline"><Server data-icon="inline-start" /> {stats.total} 个</Badge>
          <Badge variant="default">{stats.enabled} 已启用</Badge>
          <Badge variant="secondary">{stats.total - stats.enabled} 已禁用</Badge>
          {Object.entries(stats.by_protocol || {}).slice(0, 6).map(([p, c]) => (
            <Badge key={p} variant="outline">{p}: {c}</Badge>
          ))}
        </div>
      )}

      {/* Filters */}
      <div className="flex flex-wrap gap-3">
        <InputGroup className="w-56">
          <InputGroupAddon><Search /></InputGroupAddon>
          <InputGroupInput placeholder="搜索名称或服务器…" value={filter.search} onChange={(e) => setFilter((f) => ({ ...f, search: e.target.value }))} />
        </InputGroup>
        <Select items={protocolSelectOptions} value={filter.protocol || null} onValueChange={(v) => setFilter((f) => ({ ...f, protocol: v ?? "" }))}>
          <SelectTrigger className="w-36"><SelectValue /></SelectTrigger>
          <SelectContent>
            {protocolSelectOptions.map((o) => <SelectItem key={o.value ?? ""} value={o.value}>{o.label}</SelectItem>)}
          </SelectContent>
        </Select>
        <Select items={ENABLED_FILTER_ITEMS} value={filter.enabled || null} onValueChange={(v) => setFilter((f) => ({ ...f, enabled: v ?? "" }))}>
          <SelectTrigger className="w-32"><SelectValue /></SelectTrigger>
          <SelectContent>
            {ENABLED_FILTER_ITEMS.map((o) => <SelectItem key={o.value ?? ""} value={o.value}>{o.label}</SelectItem>)}
          </SelectContent>
        </Select>
        <Select items={sourceSelectOptions} value={filter.source || null} onValueChange={(v) => setFilter((f) => ({ ...f, source: v ?? "" }))}>
          <SelectTrigger className="w-40"><SelectValue /></SelectTrigger>
          <SelectContent>
            {sourceSelectOptions.map((o) => <SelectItem key={o.value ?? ""} value={o.value}>{o.label}</SelectItem>)}
          </SelectContent>
        </Select>
      </div>

      {/* Batch actions */}
      {selected.size > 0 && (
        <ButtonGroup>
          <ButtonGroupText>已选 {selected.size} 个</ButtonGroupText>
          <Button size="sm" variant="outline" onClick={() => batchMut.mutate({ action: "enable", ids: [...selected] })} disabled={batchMut.isPending}>
            <CheckSquare data-icon="inline-start" /> 启用
          </Button>
          <Button size="sm" variant="outline" onClick={() => batchMut.mutate({ action: "disable", ids: [...selected] })} disabled={batchMut.isPending}>
            <XSquare data-icon="inline-start" /> 禁用
          </Button>
          <Button size="sm" variant="outline" onClick={() => setSelected(new Set())}>取消选择</Button>
        </ButtonGroup>
      )}

      {isLoading ? (
        <Skeleton className="h-64 rounded-xl" />
      ) : !filtered.length ? (
        hasFilter ? (
          <EmptyState icon={Server} title="没有匹配的节点" description="换个筛选条件试试。" />
        ) : (
          <EmptyState icon={Server} title="暂无节点" description="添加订阅源后会自动同步节点，也可以粘贴分享链接导入。">
            <div className="flex gap-2">
              <Button variant="outline" size="sm" onClick={() => setImportOpen(true)}><Upload data-icon="inline-start" /> 导入</Button>
              <Button size="sm" onClick={openCreate}><Plus data-icon="inline-start" /> 新建</Button>
            </div>
          </EmptyState>
        )
      ) : (
        <Card className="overflow-hidden py-0">
          <Table containerClassName="max-h-[calc(100svh-300px)] overflow-y-auto">
            <TableHeader className="sticky top-0 z-10 bg-card">
              <TableRow>
                <TableHead className="w-10">
                  <Checkbox
                    aria-label="全选"
                    checked={selected.size > 0 && selected.size === filtered.length}
                    indeterminate={selected.size > 0 && selected.size < filtered.length}
                    onCheckedChange={toggleAll}
                  />
                </TableHead>
                <TableHead>名称</TableHead>
                <TableHead>协议</TableHead>
                <TableHead>服务器</TableHead>
                <TableHead>状态</TableHead>
                <TableHead>同步时间</TableHead>
                <TableHead className="text-right">操作</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {filtered.map((node) => (
                <TableRow key={node.id} data-state={selected.has(node.id) ? "selected" : undefined}>
                  <TableCell><Checkbox aria-label={`选择 ${node.name}`} checked={selected.has(node.id)} onCheckedChange={() => toggleSelect(node.id)} /></TableCell>
                  <TableCell className="font-medium max-w-[200px] truncate">{node.name}</TableCell>
                  <TableCell><Badge variant="outline">{node.protocol}</Badge></TableCell>
                  <TableCell className="text-muted-foreground">{node.server}:{node.port}</TableCell>
                  <TableCell><Badge variant={node.enabled ? "default" : "secondary"}>{node.enabled ? "启用" : "禁用"}</Badge></TableCell>
                  <TableCell className="text-muted-foreground">{timeAgo(node.last_synced_at)}</TableCell>
                  <TableCell className="text-right">
                    <div className="flex justify-end gap-1">
                      <Button variant="ghost" size="icon-sm" aria-label="复制分享链接" onClick={() => copyShareUrl(node.id)}><Copy /></Button>
                      <Button variant="ghost" size="icon-sm" aria-label="编辑" onClick={() => openEdit(node)}><Pencil /></Button>
                      <Button variant="ghost" size="icon-sm" className="text-destructive hover:text-destructive" aria-label="删除" onClick={() => setDeleteId(node.id)}><Trash2 /></Button>
                    </div>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </Card>
      )}

      {/* Create/Edit Dialog */}
      <Dialog open={dialogOpen} onOpenChange={setDialogOpen}>
        <DialogContent className="sm:max-w-lg max-h-[85vh] overflow-x-hidden overflow-y-auto">
          <DialogHeader><DialogTitle>{editId ? "编辑节点" : "新建节点"}</DialogTitle></DialogHeader>
          <FieldGroup>
            <Field>
              <FieldLabel htmlFor="node-name">名称</FieldLabel>
              <Input id="node-name" value={form.name} onChange={(e) => setForm((f) => ({ ...f, name: e.target.value }))} />
            </Field>
            <Field>
              <FieldLabel htmlFor="node-protocol">协议</FieldLabel>
              <Select
                value={form.protocol}
                onValueChange={(v) => v && setForm((f) => ({
                  ...f,
                  protocol: v,
                  config: v === "tailscale" && f.config.trim() === "{}" ? TAILSCALE_CONFIG_TEMPLATE : f.config,
                }))}
              >
                <SelectTrigger id="node-protocol" className="w-full"><SelectValue /></SelectTrigger>
                <SelectContent>
                  {NODE_PROTOCOLS.map((p) => (
                    <SelectItem key={p} value={p}>{p}</SelectItem>
                  ))}
                </SelectContent>
              </Select>
              {form.protocol === "tailscale" && (
                <FieldDescription>
                  Tailscale 节点不用填服务器和端口，会自动取 control-url（默认官方控制服务器）。只在 Surge 和 Sing-Box 中生成，Mihomo / Stash 会跳过。
                  配置项：auth-key（留空则交互式登录）、control-url、hostname、dns-server、test-url（仅 http://）、section-name（Surge 段名，默认节点名）、accept-routes（sing-box，默认 true）。
                </FieldDescription>
              )}
              {(form.protocol === "nyx" || form.protocol === "tsubasa") && (
                <FieldDescription>只写进 YAML / TOML 目标；Mihomo、Stash、Surge、Sing-Box 生成时跳过。</FieldDescription>
              )}
            </Field>
            {form.protocol !== "tailscale" && (
              <div className="grid grid-cols-3 gap-3">
                <Field className="col-span-2">
                  <FieldLabel htmlFor="node-server">服务器</FieldLabel>
                  <Input id="node-server" value={form.server} onChange={(e) => setForm((f) => ({ ...f, server: e.target.value }))} />
                </Field>
                <Field>
                  <FieldLabel htmlFor="node-port">端口</FieldLabel>
                  <Input id="node-port" type="number" value={form.port} onChange={(e) => setForm((f) => ({ ...f, port: Number(e.target.value) }))} />
                </Field>
              </div>
            )}
            <Field>
              <FieldLabel htmlFor="node-config">配置 (JSON)</FieldLabel>
              <Textarea id="node-config" value={form.config} onChange={(e) => setForm((f) => ({ ...f, config: e.target.value }))} rows={6} className="font-mono text-xs" />
            </Field>
            <Field>
              <FieldLabel htmlFor="node-tags">标签</FieldLabel>
              <Input id="node-tags" value={form.tags} onChange={(e) => setForm((f) => ({ ...f, tags: e.target.value }))} placeholder="逗号分隔" />
            </Field>
            <Field orientation="horizontal">
              <FieldLabel htmlFor="node-enabled">启用</FieldLabel>
              <Switch id="node-enabled" checked={form.enabled} onCheckedChange={(v) => setForm((f) => ({ ...f, enabled: v }))} />
            </Field>
          </FieldGroup>
          <DialogFooter>
            <Button variant="outline" onClick={() => setDialogOpen(false)}>取消</Button>
            <Button onClick={handleSave} disabled={saveMut.isPending}>
              {saveMut.isPending && <Spinner data-icon="inline-start" />}
              {editId ? "保存" : "创建"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* Import Dialog */}
      <Dialog open={importOpen} onOpenChange={setImportOpen}>
        <DialogContent>
          <DialogHeader><DialogTitle>导入节点</DialogTitle></DialogHeader>
          <Field>
            <FieldLabel htmlFor="node-import">分享链接</FieldLabel>
            <Textarea
              id="node-import"
              value={importText}
              onChange={(e) => setImportText(e.target.value)}
              rows={8}
              placeholder={"ss://...\nvless://...\nanytls://...\nnyx://...\ntsubasa://..."}
              className="font-mono text-xs"
            />
            <FieldDescription>每行一条，支持 ss、vless、anytls、hysteria2、tuic、nyx、tsubasa 等链接。</FieldDescription>
          </Field>
          <DialogFooter>
            <Button variant="outline" onClick={() => setImportOpen(false)}>取消</Button>
            <Button onClick={() => importMut.mutate(importText)} disabled={importMut.isPending || !importText.trim()}>
              {importMut.isPending && <Spinner data-icon="inline-start" />} 导入
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <ConfirmDeleteDialog
        open={deleteId !== null}
        title="删除节点"
        pending={deleteMut.isPending}
        onCancel={() => setDeleteId(null)}
        onConfirm={() => deleteId && deleteMut.mutate(deleteId)}
      />
    </Page>
  );
}
