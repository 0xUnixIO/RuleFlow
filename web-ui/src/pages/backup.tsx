import { useState } from "react";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { get, put, post } from "@/lib/api";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Card, CardAction, CardContent, CardDescription, CardFooter, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Field, FieldContent, FieldDescription, FieldGroup, FieldLabel, FieldSeparator } from "@/components/ui/field";
import { Spinner } from "@/components/ui/spinner";
import { Page, PageHeader } from "@/components/layout/page-header";
import { EmptyState } from "@/components/shared/empty-state";
import { PasswordInput } from "@/components/shared/password-input";
import { Switch } from "@/components/ui/switch";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Skeleton } from "@/components/ui/skeleton";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import { Textarea } from "@/components/ui/textarea";
import { Archive, CloudUpload, Play, Plug, RefreshCw, RotateCcw, Trash2 } from "lucide-react";
import type { BackupSettings, R2Object, SqlResult } from "@/types";

export default function BackupPage() {
  const qc = useQueryClient();

  const { data: settings, isLoading: loadingSettings } = useQuery({
    queryKey: ["backupSettings"],
    queryFn: () => get<BackupSettings>("/api/backup/settings"),
  });

  const { data: r2Objects, isLoading: loadingR2, refetch: refetchR2 } = useQuery({
    queryKey: ["r2Objects"],
    queryFn: () => get<R2Object[]>("/api/backup/r2-objects"),
    retry: false,
  });

  const [form, setForm] = useState<Partial<BackupSettings>>({});
  const merged = { ...settings, ...form } as BackupSettings;

  function field(key: keyof BackupSettings) {
    return {
      value: (form[key] ?? settings?.[key] ?? "") as string,
      onChange: (e: React.ChangeEvent<HTMLInputElement>) =>
        setForm((f) => ({ ...f, [key]: e.target.value })),
    };
  }

  const saveMut = useMutation({
    mutationFn: () => put("/api/backup/settings", merged),
    onSuccess: () => {
      toast.success("配置已保存");
      qc.invalidateQueries({ queryKey: ["backupSettings"] });
      setForm({});
    },
    onError: (e: Error) => toast.error(e.message),
  });

  const [testing, setTesting] = useState(false);
  async function handleTest() {
    setTesting(true);
    try {
      await post("/api/backup/test", {
        r2_account_id: merged.r2_account_id,
        r2_access_key_id: merged.r2_access_key_id,
        r2_secret_access_key: merged.r2_secret_access_key,
        r2_bucket_name: merged.r2_bucket_name,
      });
      toast.success("R2 连接成功");
    } catch (e: unknown) {
      toast.error(e instanceof Error ? e.message : "连接失败");
    } finally {
      setTesting(false);
    }
  }

  const triggerMut = useMutation({
    mutationFn: () => post("/api/backup/trigger"),
    onSuccess: () => {
      toast.success("备份已完成");
      refetchR2();
    },
    onError: (e: Error) => toast.error(e.message),
  });

  // 恢复确认弹窗
  const [restoreTarget, setRestoreTarget] = useState<string | null>(null);

  // SQL Executor
  const [sql, setSql] = useState("");
  const [sqlRunning, setSqlRunning] = useState(false);
  const [sqlResult, setSqlResult] = useState<SqlResult | null>(null);

  async function handleSql() {
    if (!sql.trim()) return;
    setSqlRunning(true);
    setSqlResult(null);
    try {
      const data = await post<SqlResult>("/api/admin/exec-sql", { sql: sql.trim() });
      setSqlResult(data);
    } catch (e: unknown) {
      toast.error(e instanceof Error ? e.message : "SQL 执行失败");
    } finally {
      setSqlRunning(false);
    }
  }
  const restoreMut = useMutation({
    mutationFn: (fileKey: string) => post("/api/backup/restore", { file_key: fileKey }),
    onSuccess: () => {
      toast.success("数据库已从备份恢复");
      setRestoreTarget(null);
    },
    onError: (e: Error) => {
      toast.error(e.message);
      setRestoreTarget(null);
    },
  });

  function formatBytes(bytes: number) {
    if (bytes === 0) return "—";
    if (bytes < 1024) return `${bytes} B`;
    if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
    return `${(bytes / 1024 / 1024).toFixed(2)} MB`;
  }

  function formatDate(s: string) {
    return new Date(s).toLocaleString("zh-CN", { hour12: false });
  }

  return (
    <Page className="max-w-4xl">
      <PageHeader
        title="数据备份"
        description="每 6 小时自动备份所有表到 Cloudflare R2，每张表一个 CSV，打包为 tar.gz，保留最近 6 份"
      />

      {/* R2 配置 */}
      <Card>
        <CardHeader>
          <CardTitle>Cloudflare R2 配置</CardTitle>
          <CardDescription>备份文件上传到这个存储桶。</CardDescription>
        </CardHeader>
        <CardContent>
          {loadingSettings ? (
            <div className="flex flex-col gap-3">
              {[...Array(4)].map((_, i) => <Skeleton key={i} className="h-9 w-full" />)}
            </div>
          ) : (
            <FieldGroup>
              <Field orientation="horizontal">
                <FieldContent>
                  <FieldLabel htmlFor="bk-enabled">启用自动备份</FieldLabel>
                  <FieldDescription>关闭后定时任务不执行，手动触发仍可用。</FieldDescription>
                </FieldContent>
                <Switch
                  id="bk-enabled"
                  checked={form.enabled ?? settings?.enabled ?? false}
                  onCheckedChange={(v) => setForm((f) => ({ ...f, enabled: v }))}
                />
              </Field>
              <FieldSeparator />
              <div className="grid gap-4 sm:grid-cols-2">
                <Field>
                  <FieldLabel htmlFor="bk-account">Account ID</FieldLabel>
                  <Input id="bk-account" placeholder="xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx" {...field("r2_account_id")} />
                </Field>
                <Field>
                  <FieldLabel htmlFor="bk-bucket">Bucket Name</FieldLabel>
                  <Input id="bk-bucket" placeholder="my-backup-bucket" {...field("r2_bucket_name")} />
                </Field>
                <Field>
                  <FieldLabel htmlFor="bk-key-id">Access Key ID</FieldLabel>
                  <Input id="bk-key-id" placeholder="Access Key ID" {...field("r2_access_key_id")} />
                </Field>
                <Field>
                  <FieldLabel htmlFor="bk-secret">Secret Access Key</FieldLabel>
                  <PasswordInput
                    id="bk-secret"
                    autoComplete="off"
                    placeholder={settings?.r2_secret_access_key ? "••••••••（已设置）" : "Secret Access Key"}
                    {...field("r2_secret_access_key")}
                  />
                </Field>
              </div>
            </FieldGroup>
          )}
        </CardContent>
        {!loadingSettings && (
          <CardFooter className="gap-2 border-t">
            <Button variant="outline" size="sm" onClick={handleTest} disabled={testing || !merged.r2_account_id}>
              {testing ? <Spinner data-icon="inline-start" /> : <Plug data-icon="inline-start" />}
              测试连接
            </Button>
            <Button size="sm" onClick={() => saveMut.mutate()} disabled={saveMut.isPending}>
              {saveMut.isPending && <Spinner data-icon="inline-start" />}
              保存配置
            </Button>
          </CardFooter>
        )}
      </Card>

      {/* 备份文件：手动备份 + R2 文件列表（从 R2 直接查询） */}
      <Card>
        <CardHeader>
          <CardTitle>备份文件</CardTitle>
          <CardDescription>R2 中现有的备份；“立即备份”不受启用开关限制。</CardDescription>
          <CardAction className="flex gap-2">
            <Button variant="outline" size="sm" onClick={() => refetchR2()} disabled={loadingR2}>
              {loadingR2 ? <Spinner data-icon="inline-start" /> : <RefreshCw data-icon="inline-start" />}
              刷新
            </Button>
            <Button size="sm" onClick={() => triggerMut.mutate()} disabled={triggerMut.isPending}>
              {triggerMut.isPending ? <Spinner data-icon="inline-start" /> : <CloudUpload data-icon="inline-start" />}
              {triggerMut.isPending ? "备份中…" : "立即备份"}
            </Button>
          </CardAction>
        </CardHeader>
        <CardContent>
          {loadingR2 ? (
            <div className="flex flex-col gap-2">
              {[...Array(3)].map((_, i) => <Skeleton key={i} className="h-10 w-full" />)}
            </div>
          ) : !r2Objects?.length ? (
            <EmptyState icon={Archive} title="暂无备份文件" description="配置好 R2 后点“立即备份”，或等待定时备份。" />
          ) : (
            <Table containerClassName="rounded-md border">
              <TableHeader>
                <TableRow>
                  <TableHead>文件名</TableHead>
                  <TableHead>大小</TableHead>
                  <TableHead>上传时间</TableHead>
                  <TableHead className="w-20" />
                </TableRow>
              </TableHeader>
              <TableBody>
                {r2Objects.map((obj) => (
                  <TableRow key={obj.key}>
                    <TableCell className="font-mono text-xs max-w-[260px] truncate" title={obj.key}>
                      {obj.key}
                    </TableCell>
                    <TableCell>{formatBytes(obj.size)}</TableCell>
                    <TableCell className="text-muted-foreground whitespace-nowrap">{formatDate(obj.last_modified)}</TableCell>
                    <TableCell>
                      <Button variant="outline" size="sm" onClick={() => setRestoreTarget(obj.key)}>
                        <RotateCcw data-icon="inline-start" />
                        恢复
                      </Button>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </CardContent>
      </Card>

      {/* SQL Executor */}
      <Card>
        <CardHeader>
          <CardTitle>SQL 执行器</CardTitle>
          <CardDescription>直接在数据库上执行，⌘/Ctrl + Enter 运行。</CardDescription>
        </CardHeader>
        <CardContent className="flex flex-col gap-4">
          <Field>
            <FieldLabel htmlFor="bk-sql" className="sr-only">SQL 语句</FieldLabel>
            <Textarea
              id="bk-sql"
              value={sql}
              onChange={(e) => setSql(e.target.value)}
              rows={4}
              className="font-mono text-xs"
              placeholder="SELECT * FROM ..."
              onKeyDown={(e) => { if ((e.metaKey || e.ctrlKey) && e.key === "Enter") handleSql(); }}
            />
          </Field>
          <div className="flex gap-2">
            <Button onClick={handleSql} disabled={sqlRunning || !sql.trim()} size="sm">
              {sqlRunning ? <Spinner data-icon="inline-start" /> : <Play data-icon="inline-start" />}
              执行
            </Button>
            <Button variant="outline" size="sm" onClick={() => { setSql(""); setSqlResult(null); }}>
              <Trash2 data-icon="inline-start" /> 清空
            </Button>
          </div>
          {sqlResult && (
            sqlResult.type === "select" && sqlResult.rows?.length > 0 ? (
              <Table containerClassName="max-h-96 overflow-auto rounded-md border">
                <TableHeader>
                  <TableRow>{sqlResult.columns.map((c) => <TableHead key={c} className="text-xs">{c}</TableHead>)}</TableRow>
                </TableHeader>
                <TableBody>
                  {sqlResult.rows.slice(0, 500).map((row, i) => (
                    <TableRow key={i}>
                      {sqlResult.columns.map((c) => (
                        <TableCell key={c} className="text-xs font-mono max-w-[200px] truncate">{String(row[c] ?? "NULL")}</TableCell>
                      ))}
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            ) : (
              <p className="text-sm text-muted-foreground">
                {sqlResult.type === "select" ? "无返回行" : `影响 ${sqlResult.rows_affected} 行`}
              </p>
            )
          )}
        </CardContent>
      </Card>

      {/* 恢复确认弹窗 */}
      <AlertDialog open={!!restoreTarget} onOpenChange={(open) => !open && setRestoreTarget(null)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>确认恢复数据库？</AlertDialogTitle>
            <AlertDialogDescription render={<div className="flex flex-col gap-2" />}>
              <p>即将从以下备份恢复数据库：</p>
              <p className="font-mono text-xs bg-muted rounded px-2 py-1.5 break-all">{restoreTarget}</p>
              <p className="text-destructive font-medium">此操作将清空当前所有数据并替换为备份内容，不可撤销。</p>
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={restoreMut.isPending}>取消</AlertDialogCancel>
            <AlertDialogAction
              variant="destructive"
              onClick={() => restoreTarget && restoreMut.mutate(restoreTarget)}
              disabled={restoreMut.isPending}
            >
              {restoreMut.isPending && <Spinner data-icon="inline-start" />}
              确认恢复
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </Page>
  );
}
