import { useState } from "react";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { get, post, put, del } from "@/lib/api";
import type { ConfigPolicy, Subscription, Template, Node } from "@/types";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Card, CardAction, CardContent, CardDescription, CardFooter, CardHeader, CardTitle } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { Switch } from "@/components/ui/switch";
import { Skeleton } from "@/components/ui/skeleton";
import { Checkbox } from "@/components/ui/checkbox";
import { ButtonGroup } from "@/components/ui/button-group";
import { Field, FieldContent, FieldDescription, FieldGroup, FieldLabel, FieldLegend, FieldSet } from "@/components/ui/field";
import { InputGroup, InputGroupAddon, InputGroupButton, InputGroupInput } from "@/components/ui/input-group";
import { Spinner } from "@/components/ui/spinner";
import { Page, PageHeader } from "@/components/layout/page-header";
import { EmptyState } from "@/components/shared/empty-state";
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogFooter } from "@/components/ui/dialog";
import { ConfirmDeleteDialog } from "@/components/shared/confirm-delete-dialog";
import { TARGETS, baseTemplateTargetsFor, targetLabel, templateTargetsFor } from "@/lib/options";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Plus, Pencil, Trash2, Copy, RefreshCw, ShieldCheck, Link2 } from "lucide-react";

const emptyForm = { name: "", description: "", target: "mihomo", template_name: "", base_template_name: "", enabled: true, subscription_ids: [] as number[], node_ids: [] as number[] };
const TEMPLATE_DEFAULT_BASE = "__template__";

export default function ConfigsPage() {
  const qc = useQueryClient();
  const [dialogOpen, setDialogOpen] = useState(false);
  const [editId, setEditId] = useState<number | null>(null);
  const [form, setForm] = useState(emptyForm);
  const [deleteId, setDeleteId] = useState<number | null>(null);

  const { data: policies, isLoading } = useQuery({ queryKey: ["configPolicies"], queryFn: () => get<ConfigPolicy[]>("/api/config-policies") });
  const { data: subs } = useQuery({ queryKey: ["subscriptions"], queryFn: () => get<Subscription[]>("/api/subscriptions") });
  const { data: templates } = useQuery({ queryKey: ["templates"], queryFn: () => get<Template[]>("/api/templates") });
  const { data: nodes } = useQuery({ queryKey: ["nodes"], queryFn: () => get<Node[]>("/api/nodes") });

  const manualNodes = nodes?.filter((n) => !n.source_id) ?? [];
  // 换输出格式时，原来选的模板不适用就清空
  const templateFits = (name: string, target: string) =>
    !name || (templates ?? []).some((t) => t.name === name && templateTargetsFor(target).includes(t.target));
  // 只列出当前输出格式能用的模板
  const templateItems = (templates ?? [])
    .filter((t) => templateTargetsFor(form.target).includes(t.target))
    .map((t) => ({ value: t.name, label: t.target === "toml" && form.target !== "toml" ? `${t.name}（通用）` : t.name }));
  // 选了通用模板、输出其他格式时，可以单独指定基础配置（同格式的模板）
  const usesUniversal = form.target !== "toml" && (templates ?? []).some((t) => t.name === form.template_name && t.target === "toml");
  const baseFits = (name: string, target: string) =>
    !name || (templates ?? []).some((t) => t.name === name && baseTemplateTargetsFor(target).includes(t.target));
  const baseItems = [
    { value: TEMPLATE_DEFAULT_BASE, label: "用模板里指定的" },
    ...(templates ?? [])
      .filter((t) => baseTemplateTargetsFor(form.target).includes(t.target))
      .map((t) => ({ value: t.name, label: t.name })),
  ];

  const saveMut = useMutation({
    mutationFn: (data: typeof form) =>
      editId ? put(`/api/config-policies/${editId}`, data) : post("/api/config-policies", data),
    onSuccess: () => {
      toast.success(editId ? "已更新" : "已创建");
      qc.invalidateQueries({ queryKey: ["configPolicies"] });
      setDialogOpen(false);
    },
    onError: (e: Error) => toast.error(e.message),
  });

  const deleteMut = useMutation({
    mutationFn: (id: number) => del(`/api/config-policies/${id}`),
    onSuccess: () => {
      toast.success("已删除");
      qc.invalidateQueries({ queryKey: ["configPolicies"] });
      setDeleteId(null);
    },
    onError: (e: Error) => toast.error(e.message),
  });

  function openCreate() { setEditId(null); setForm(emptyForm); setDialogOpen(true); }
  function openEdit(p: ConfigPolicy) {
    setEditId(p.id);
    setForm({
      name: p.name, description: p.description, target: p.target,
      template_name: p.template_name, base_template_name: p.base_template_name || "", enabled: p.enabled,
      subscription_ids: p.subscription_ids || [], node_ids: p.node_ids || [],
    });
    setDialogOpen(true);
  }

  async function copySubscribeUrl(token: string) {
    const url = `${window.location.origin}/subscribe?token=${token}`;
    await navigator.clipboard.writeText(url);
    toast.success("订阅 URL 已复制");
  }

  async function clearCache(id: number) {
    try {
      await del(`/api/config-policies/${id}/cache`);
      toast.success("Cache 已清除");
    } catch (e: unknown) { toast.error(e instanceof Error ? e.message : "操作失败"); }
  }

  function toggleSubId(id: number) {
    setForm((f) => ({
      ...f,
      subscription_ids: f.subscription_ids.includes(id)
        ? f.subscription_ids.filter((x) => x !== id)
        : [...f.subscription_ids, id],
    }));
  }

  function toggleNodeId(id: number) {
    setForm((f) => ({
      ...f,
      node_ids: f.node_ids.includes(id)
        ? f.node_ids.filter((x) => x !== id)
        : [...f.node_ids, id],
    }));
  }

  return (
    <Page>
      <PageHeader
        title="配置策略"
        description="把订阅源、节点和模板组合成一条订阅链接"
        actions={<Button size="sm" onClick={openCreate}><Plus data-icon="inline-start" /> 新建</Button>}
      />

      {isLoading ? (
        <div className="grid gap-4 sm:grid-cols-2">{[1, 2].map((i) => <Skeleton key={i} className="h-48 rounded-xl" />)}</div>
      ) : !policies?.length ? (
        <EmptyState icon={ShieldCheck} title="暂无配置策略" description="新建一条策略，选好目标格式、模板和订阅源，就能得到订阅链接。">
          <Button size="sm" onClick={openCreate}><Plus data-icon="inline-start" /> 新建策略</Button>
        </EmptyState>
      ) : (
        <div className="grid gap-4 sm:grid-cols-2">
          {policies.map((p) => (
            <Card key={p.id}>
              <CardHeader>
                <CardTitle className="truncate">{p.name}</CardTitle>
                <CardDescription>
                  模板 {p.template_name || "—"} · 订阅 {p.subscription_ids?.length || 0} · 节点 {p.node_ids?.length || 0}
                </CardDescription>
                <CardAction className="flex gap-1.5">
                  <Badge variant="outline">{targetLabel(p.target)}</Badge>
                  <Badge variant={p.enabled ? "default" : "secondary"}>{p.enabled ? "启用" : "禁用"}</Badge>
                </CardAction>
              </CardHeader>
              <CardContent className="flex flex-col gap-3">
                {p.description && <p className="text-sm text-muted-foreground">{p.description}</p>}
                <InputGroup>
                  <InputGroupAddon><Link2 /></InputGroupAddon>
                  <InputGroupInput readOnly value={`/subscribe?token=${p.token}`} className="font-mono text-xs" aria-label="订阅路径" />
                  <InputGroupAddon align="inline-end">
                    <InputGroupButton size="icon-xs" aria-label="复制订阅 URL" onClick={() => copySubscribeUrl(p.token)}><Copy /></InputGroupButton>
                  </InputGroupAddon>
                </InputGroup>
              </CardContent>
              <CardFooter className="mt-auto">
                <ButtonGroup>
                  <Button variant="outline" size="sm" onClick={() => openEdit(p)}><Pencil data-icon="inline-start" /> 编辑</Button>
                  <Button variant="outline" size="sm" onClick={() => clearCache(p.id)}><RefreshCw data-icon="inline-start" /> 清除缓存</Button>
                  <Button variant="outline" size="sm" className="text-destructive hover:text-destructive" onClick={() => setDeleteId(p.id)}><Trash2 data-icon="inline-start" /> 删除</Button>
                </ButtonGroup>
              </CardFooter>
            </Card>
          ))}
        </div>
      )}

      <Dialog open={dialogOpen} onOpenChange={setDialogOpen}>
        <DialogContent className="sm:max-w-lg max-h-[85vh] overflow-x-hidden overflow-y-auto">
          <DialogHeader><DialogTitle>{editId ? "编辑策略" : "新建策略"}</DialogTitle></DialogHeader>
          <FieldGroup>
            <Field>
              <FieldLabel htmlFor="policy-name">名称</FieldLabel>
              <Input id="policy-name" value={form.name} onChange={(e) => setForm((f) => ({ ...f, name: e.target.value }))} />
            </Field>
            <div className="grid grid-cols-2 gap-3">
              <Field>
                <FieldLabel htmlFor="policy-target">目标格式</FieldLabel>
                <Select items={TARGETS} value={form.target} onValueChange={(v) => v && setForm((f) => ({ ...f, target: v, template_name: templateFits(f.template_name, v) ? f.template_name : "", base_template_name: baseFits(f.base_template_name, v) ? f.base_template_name : "" }))}>
                  <SelectTrigger id="policy-target" className="w-full"><SelectValue /></SelectTrigger>
                  <SelectContent>{TARGETS.map((t) => <SelectItem key={t.value} value={t.value}>{t.label}</SelectItem>)}</SelectContent>
                </Select>
              </Field>
              <Field>
                <FieldLabel htmlFor="policy-template">模板</FieldLabel>
                <Select items={templateItems} value={form.template_name || null} onValueChange={(v) => setForm((f) => ({ ...f, template_name: v ?? "" }))}>
                  <SelectTrigger id="policy-template" className="w-full"><SelectValue placeholder="选择…" /></SelectTrigger>
                  <SelectContent>{templateItems.map((t) => <SelectItem key={t.value} value={t.value}>{t.label}</SelectItem>)}</SelectContent>
                </Select>
              </Field>
            </div>
            {usesUniversal && (
              <Field>
                <FieldLabel htmlFor="policy-base">基础配置</FieldLabel>
                <Select
                  items={baseItems}
                  value={form.base_template_name || TEMPLATE_DEFAULT_BASE}
                  onValueChange={(v) => setForm((f) => ({ ...f, base_template_name: !v || v === TEMPLATE_DEFAULT_BASE ? "" : v }))}
                >
                  <SelectTrigger id="policy-base" className="w-full"><SelectValue /></SelectTrigger>
                  <SelectContent>{baseItems.map((t) => <SelectItem key={t.value} value={t.value}>{t.label}</SelectItem>)}</SelectContent>
                </Select>
                <FieldDescription>通用模板只管分组和规则；{targetLabel(form.target)} 自己的设置（DNS、入站等）取自这里选的同格式模板。</FieldDescription>
              </Field>
            )}
            <Field>
              <FieldLabel htmlFor="policy-desc">描述</FieldLabel>
              <Textarea id="policy-desc" value={form.description} onChange={(e) => setForm((f) => ({ ...f, description: e.target.value }))} rows={2} />
            </Field>
            <Field orientation="horizontal">
              <FieldContent>
                <FieldLabel htmlFor="policy-enabled">启用</FieldLabel>
                <FieldDescription>停用后订阅链接返回错误。</FieldDescription>
              </FieldContent>
              <Switch id="policy-enabled" checked={form.enabled} onCheckedChange={(v) => setForm((f) => ({ ...f, enabled: v }))} />
            </Field>
            {subs && subs.length > 0 && (
              <FieldSet>
                <FieldLegend variant="label">订阅源</FieldLegend>
                <FieldGroup data-slot="checkbox-group" className="max-h-36 overflow-y-auto rounded-md border p-3">
                  {subs.map((s) => (
                    <Field key={s.id} orientation="horizontal">
                      <Checkbox id={`policy-sub-${s.id}`} checked={form.subscription_ids.includes(s.id)} onCheckedChange={() => toggleSubId(s.id)} />
                      <FieldLabel htmlFor={`policy-sub-${s.id}`} className="font-normal">{s.name}</FieldLabel>
                    </Field>
                  ))}
                </FieldGroup>
              </FieldSet>
            )}
            {manualNodes.length > 0 && (
              <FieldSet>
                <FieldLegend variant="label">手动节点</FieldLegend>
                <FieldGroup data-slot="checkbox-group" className="max-h-36 overflow-y-auto rounded-md border p-3">
                  {manualNodes.map((n) => (
                    <Field key={n.id} orientation="horizontal">
                      <Checkbox id={`policy-node-${n.id}`} checked={form.node_ids.includes(n.id)} onCheckedChange={() => toggleNodeId(n.id)} />
                      <FieldLabel htmlFor={`policy-node-${n.id}`} className="font-normal">
                        {n.name} <Badge variant="outline">{n.protocol}</Badge>
                      </FieldLabel>
                    </Field>
                  ))}
                </FieldGroup>
              </FieldSet>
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
        title="删除策略"
        pending={deleteMut.isPending}
        onCancel={() => setDeleteId(null)}
        onConfirm={() => deleteId && deleteMut.mutate(deleteId)}
      />
    </Page>
  );
}
