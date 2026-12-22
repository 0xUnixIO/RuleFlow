import { useState } from "react";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { get, post, put, del } from "@/lib/api";
import type { Template } from "@/types";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Card, CardAction, CardContent, CardDescription, CardFooter, CardHeader, CardTitle } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Input } from "@/components/ui/input";
import { ButtonGroup } from "@/components/ui/button-group";
import { Field, FieldDescription, FieldError, FieldGroup, FieldLabel } from "@/components/ui/field";
import { Spinner } from "@/components/ui/spinner";
import { Page, PageHeader } from "@/components/layout/page-header";
import { EmptyState } from "@/components/shared/empty-state";
import { Switch } from "@/components/ui/switch";
import { Skeleton } from "@/components/ui/skeleton";
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogFooter } from "@/components/ui/dialog";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Plus, Pencil, Trash2, CheckCircle2, FileCode2, Globe, GlobeLock, ExternalLink } from "lucide-react";
import CodeEditor from "@/components/shared/code-editor";
import { ConfirmDeleteDialog } from "@/components/shared/confirm-delete-dialog";
import { TEMPLATE_TYPES, targetLabel, templateTypeLabel } from "@/lib/options";

type TargetCheck = { target: string; error?: string; warnings?: string[] };
type ValidationResult = { message: string; warnings?: string[]; targets?: TargetCheck[] };
type ValidState = ValidationResult & { ok: boolean };

const emptyForm = { name: "", description: "", content: "", target: "mihomo", is_public: false, tags: "" };

function editorLang(target: string): "yaml" | "json5" | "plain" {
  if (target === "sing-box") return "json5";
  return target === "toml" ? "plain" : "yaml";
}

export default function TemplatesPage() {
  const qc = useQueryClient();
  const [dialogOpen, setDialogOpen] = useState(false);
  const [editId, setEditId] = useState<number | null>(null);
  const [form, setForm] = useState(emptyForm);
  const [deleteId, setDeleteId] = useState<number | null>(null);
  const [validating, setValidating] = useState(false);
  const [validResult, setValidResult] = useState<ValidState | null>(null);

  const { data: templates, isLoading } = useQuery({
    queryKey: ["templates"],
    queryFn: () => get<Template[]>("/api/templates"),
  });

  const saveMut = useMutation({
    mutationFn: (data: Record<string, unknown>) =>
      editId ? put(`/api/templates/${editId}`, data) : post("/api/templates", data),
    onSuccess: () => {
      toast.success(editId ? "已更新" : "已创建");
      qc.invalidateQueries({ queryKey: ["templates"] });
      setDialogOpen(false);
    },
    onError: (e: Error) => toast.error(e.message),
  });

  const deleteMut = useMutation({
    mutationFn: (id: number) => del(`/api/templates/${id}`),
    onSuccess: () => {
      toast.success("已删除");
      qc.invalidateQueries({ queryKey: ["templates"] });
      setDeleteId(null);
    },
    onError: (e: Error) => toast.error(e.message),
  });

  const togglePublicMut = useMutation({
    mutationFn: (t: Template) => put(`/api/templates/${t.id}`, { ...t, is_public: !t.is_public }),
    onSuccess: (_data, t) => {
      toast.success(t.is_public ? "已设为私有" : "已设为公开");
      qc.invalidateQueries({ queryKey: ["templates"] });
    },
    onError: (e: Error) => toast.error(e.message),
  });

  function openCreate() {
    setEditId(null);
    setForm(emptyForm);
    setValidResult(null);
    setDialogOpen(true);
  }

  function openEdit(t: Template) {
    setEditId(t.id);
    setForm({ name: t.name, description: t.description, content: t.content, target: t.target, is_public: t.is_public, tags: (t.tags || []).join(", ") });
    setValidResult(null);
    setDialogOpen(true);
  }

  function handleSave() {
    saveMut.mutate({
      name: form.name, description: form.description, content: form.content,
      target: form.target, is_public: form.is_public,
      tags: form.tags.split(",").map((s) => s.trim()).filter(Boolean),
    });
  }

  async function handleValidate() {
    setValidating(true);
    setValidResult(null);
    try {
      const res = await post<ValidationResult>("/api/templates/validate", { content: form.content, target: form.target });
      setValidResult({ ok: true, ...res });
    } catch (e: unknown) {
      setValidResult({ ok: false, message: e instanceof Error ? e.message : "校验失败" });
    } finally {
      setValidating(false);
    }
  }

  const exampleUrl = TEMPLATE_TYPES.find((t) => t.value === form.target)?.example;

  return (
    <Page>
      <PageHeader
        title="配置模板"
        description="生成配置时套用的模板，节点和规则在生成时填入"
        actions={<Button size="sm" onClick={openCreate}><Plus data-icon="inline-start" /> 新建</Button>}
      />

      {isLoading ? (
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">{[1, 2, 3].map((i) => <Skeleton key={i} className="h-48 rounded-xl" />)}</div>
      ) : !templates?.length ? (
        <EmptyState icon={FileCode2} title="暂无模板" description="新建一个模板，或者从参考模板开始改。">
          <Button size="sm" onClick={openCreate}><Plus data-icon="inline-start" /> 新建模板</Button>
        </EmptyState>
      ) : (
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {templates.map((t) => (
            <Card key={t.id}>
              <CardHeader>
                <CardTitle className="truncate">{t.name}</CardTitle>
                {t.description && <CardDescription className="line-clamp-2">{t.description}</CardDescription>}
                <CardAction className="flex gap-1.5">
                  <Badge variant="outline">{templateTypeLabel(t.target)}</Badge>
                  {t.is_public && <Badge variant="secondary">公开</Badge>}
                </CardAction>
              </CardHeader>
              <CardContent>
                <pre className="max-h-20 overflow-hidden rounded-md bg-muted p-2 text-[10px] whitespace-pre-wrap break-all text-muted-foreground">
                  {t.content.slice(0, 200)}{t.content.length > 200 ? "…" : ""}
                </pre>
              </CardContent>
              <CardFooter className="mt-auto">
                <ButtonGroup>
                  <Button
                    variant="outline" size="sm"
                    className={t.is_public ? "text-emerald-500 hover:text-emerald-600" : undefined}
                    onClick={() => togglePublicMut.mutate(t)}
                    title={t.is_public ? "设为私有" : "设为公开"}
                  >
                    {t.is_public ? <Globe data-icon="inline-start" /> : <GlobeLock data-icon="inline-start" />}
                    {t.is_public ? "公开" : "私有"}
                  </Button>
                  <Button variant="outline" size="sm" onClick={() => openEdit(t)}>
                    <Pencil data-icon="inline-start" /> 编辑
                  </Button>
                  <Button variant="outline" size="sm" className="text-destructive hover:text-destructive" onClick={() => setDeleteId(t.id)}>
                    <Trash2 data-icon="inline-start" /> 删除
                  </Button>
                </ButtonGroup>
              </CardFooter>
            </Card>
          ))}
        </div>
      )}

      <Dialog open={dialogOpen} onOpenChange={setDialogOpen}>
        <DialogContent className="sm:max-w-4xl w-[90vw] max-h-[90vh] overflow-hidden flex flex-col">
          <DialogHeader><DialogTitle>{editId ? "编辑模板" : "新建模板"}</DialogTitle></DialogHeader>
          <FieldGroup className="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 pb-1">
            <div className="grid grid-cols-2 gap-3">
              <Field>
                <FieldLabel htmlFor="tpl-name">名称</FieldLabel>
                <Input id="tpl-name" value={form.name} onChange={(e) => setForm((f) => ({ ...f, name: e.target.value }))} />
              </Field>
              <Field>
                <div className="flex items-center justify-between">
                  <FieldLabel htmlFor="tpl-target">目标格式</FieldLabel>
                  {exampleUrl && (
                    <Button variant="link" size="xs" className="h-auto p-0 text-muted-foreground" render={<a href={exampleUrl} target="_blank" rel="noreferrer" />}>
                      参考模板 <ExternalLink data-icon="inline-end" />
                    </Button>
                  )}
                </div>
                <Select items={TEMPLATE_TYPES} value={form.target} onValueChange={(v) => v && setForm((f) => ({ ...f, target: v }))}>
                  <SelectTrigger id="tpl-target" className="w-full"><SelectValue /></SelectTrigger>
                  <SelectContent>{TEMPLATE_TYPES.map((t) => <SelectItem key={t.value} value={t.value}>{t.label}</SelectItem>)}</SelectContent>
                </Select>
              </Field>
            </div>
            <Field>
              <FieldLabel htmlFor="tpl-desc">描述</FieldLabel>
              <Input id="tpl-desc" value={form.description} onChange={(e) => setForm((f) => ({ ...f, description: e.target.value }))} />
            </Field>
            <Field data-invalid={validResult && !validResult.ok ? true : undefined}>
              <div className="flex items-center justify-between">
                <FieldLabel>内容</FieldLabel>
                <Button variant="outline" size="sm" onClick={handleValidate} disabled={validating || !form.content}>
                  {validating ? <Spinner data-icon="inline-start" /> : <CheckCircle2 data-icon="inline-start" />} 校验
                </Button>
              </div>
              <CodeEditor
                value={form.content}
                onChange={(v) => setForm((f) => ({ ...f, content: v }))}
                language={editorLang(form.target)}
                placeholder="模板内容…"
                className="h-96"
              />
              {form.target === "toml" && !validResult && (
                <FieldDescription>
                  通用模板：分组、规则、规则集写一份，可以生成所有输出格式。各格式自己的设置（DNS、入站、MITM 等）写在同格式的模板里，用 [targets.格式] base 引用。
                </FieldDescription>
              )}
              {validResult?.ok && <ValidationSummary result={validResult} />}
              {validResult && !validResult.ok && <FieldError>{validResult.message}</FieldError>}
            </Field>
            <div className="grid gap-3 sm:grid-cols-[1fr_auto] sm:items-end">
              <Field>
                <FieldLabel htmlFor="tpl-tags">标签</FieldLabel>
                <Input id="tpl-tags" value={form.tags} onChange={(e) => setForm((f) => ({ ...f, tags: e.target.value }))} placeholder="逗号分隔" />
              </Field>
              <Field orientation="horizontal" className="h-8">
                <FieldLabel htmlFor="tpl-public">公开</FieldLabel>
                <Switch id="tpl-public" checked={form.is_public} onCheckedChange={(v) => setForm((f) => ({ ...f, is_public: v }))} />
              </Field>
            </div>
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

      <ConfirmDeleteDialog
        open={deleteId !== null}
        title="删除模板"
        pending={deleteMut.isPending}
        onCancel={() => setDeleteId(null)}
        onConfirm={() => deleteId && deleteMut.mutate(deleteId)}
      />
    </Page>
  );
}

function ValidationSummary({ result }: { result: ValidState }) {
  const clean = !result.warnings?.length && !result.targets?.some((t) => t.error || t.warnings?.length);
  return (
    <div className="flex flex-col gap-2 text-xs">
      <FieldDescription className={clean ? "text-emerald-500" : "text-amber-600 dark:text-amber-400"}>{result.message}</FieldDescription>
      {result.targets && (
        <ul className="flex flex-col gap-1.5">
          {result.targets.map((t) => (
            <li key={t.target} className="flex flex-col gap-0.5">
              <div className="flex items-center gap-2">
                <Badge variant="outline">{targetLabel(t.target)}</Badge>
                {t.error ? (
                  <span className="text-destructive">生成失败：{t.error}</span>
                ) : t.warnings?.length ? (
                  <span className="text-amber-600 dark:text-amber-400">可生成，去掉了 {t.warnings.length} 项</span>
                ) : (
                  <span className="text-emerald-500">可生成</span>
                )}
              </div>
              {!t.error && t.warnings?.map((w) => (
                <span key={w} className="pl-2 text-muted-foreground">· {w}</span>
              ))}
            </li>
          ))}
        </ul>
      )}
      {!!result.warnings?.length && (
        <details className="text-muted-foreground">
          <summary className="cursor-pointer">规则问题 {result.warnings.length} 个</summary>
          <ul className="mt-1 flex max-h-48 flex-col gap-0.5 overflow-y-auto">
            {result.warnings.map((w, i) => <li key={i}>· {w}</li>)}
          </ul>
        </details>
      )}
    </div>
  );
}
