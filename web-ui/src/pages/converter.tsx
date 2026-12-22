import { useEffect, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Badge } from "@/components/ui/badge";
import { Copy, ExternalLink, Shield } from "lucide-react";
import { toast } from "sonner";
import { Toaster } from "@/components/ui/sonner";
import { TARGETS } from "@/lib/options";

interface PublicTemplate { id: number; name: string; target: string; content?: string; }

async function fetchPublic<T>(url: string): Promise<T> {
  const res = await fetch(url);
  const body = await res.json();
  if (!body.success) throw new Error(body.error || "请求失败");
  return body.data as T;
}

/** 输入停止 delay 毫秒后才更新，避免每次按键都请求预览。 */
function useDebounced<T>(value: T, delay: number): T {
  const [debounced, setDebounced] = useState(value);
  useEffect(() => {
    const timer = setTimeout(() => setDebounced(value), delay);
    return () => clearTimeout(timer);
  }, [value, delay]);
  return debounced;
}

export default function ConverterPage() {
  const [subUrl, setSubUrl] = useState("");
  const [target, setTarget] = useState("mihomo");
  const [chosenTemplate, setChosenTemplate] = useState<string | null>(null);

  const { data: templates = [] } = useQuery({
    queryKey: ["publicTemplates"],
    queryFn: () => fetchPublic<PublicTemplate[]>("/api/templates/public"),
  });

  // yaml / toml 模板内容同为 mihomo 格式的 YAML，这两个目标可共用 mihomo、yaml、toml 模板
  const templateTargets = target === "yaml" || target === "toml" ? ["mihomo", "yaml", "toml"] : [target];
  const filteredTemplates = templates.filter((t) => templateTargets.includes(t.target));
  // 所选模板不适用于当前格式时，改用第一个可用模板
  const selectedTemplate =
    filteredTemplates.find((t) => t.name === chosenTemplate) ?? filteredTemplates[0];
  const templateId = selectedTemplate ? String(selectedTemplate.id) : "";
  const templateItems = filteredTemplates.map((t) => ({ value: t.name, label: t.name }));

  const { data: templateContent = "" } = useQuery({
    queryKey: ["publicTemplate", templateId],
    queryFn: () => fetchPublic<PublicTemplate>(`/api/templates/public/${templateId}`).then((t) => t.content || ""),
    enabled: !!templateId,
  });

  const convertUrl = subUrl && templateId
    ? `${window.location.origin}/convert?url=${encodeURIComponent(subUrl)}&target=${target}&template=${templateId}`
    : "";

  const previewPath = useDebounced(
    subUrl && templateId ? `/convert?url=${encodeURIComponent(subUrl)}&target=${target}&template=${templateId}` : "",
    800,
  );
  const { data: preview = "", isFetching: loading } = useQuery({
    queryKey: ["convertPreview", previewPath],
    queryFn: () => fetch(previewPath).then((r) => r.text()).catch(() => "获取预览失败"),
    enabled: !!previewPath,
  });

  async function copyUrl() {
    if (!convertUrl) return;
    await navigator.clipboard.writeText(convertUrl);
    toast.success("URL 已复制");
  }

  return (
    <div className="min-h-screen bg-background">
      <Toaster theme="dark" position="bottom-right" richColors closeButton />
      <div className="mx-auto max-w-4xl p-6 space-y-6">
        <div className="flex items-center gap-3">
          <div className="flex size-9 items-center justify-center rounded-lg bg-primary text-primary-foreground">
            <Shield className="size-5" />
          </div>
          <div>
            <h1 className="font-heading text-2xl font-bold tracking-tight">订阅转换</h1>
            <p className="text-sm text-muted-foreground">将订阅链接转换为不同客户端格式</p>
          </div>
        </div>

        <Card>
          <CardContent className="pt-6 space-y-4">
            <div className="space-y-2">
              <Label>订阅 URL</Label>
              <Input value={subUrl} onChange={(e) => setSubUrl(e.target.value)} placeholder="https://your-subscription-url..." />
            </div>
            <div className="grid grid-cols-2 gap-3">
              <div className="space-y-2">
                <Label>输出格式</Label>
                <Select items={TARGETS} value={target} onValueChange={(v) => v && setTarget(v)}>
                  <SelectTrigger className="w-full"><SelectValue /></SelectTrigger>
                  <SelectContent>{TARGETS.map((t) => <SelectItem key={t.value} value={t.value}>{t.label}</SelectItem>)}</SelectContent>
                </Select>
              </div>
              <div className="space-y-2">
                <Label>模板</Label>
                <Select items={templateItems} value={selectedTemplate?.name ?? null} onValueChange={setChosenTemplate} disabled={filteredTemplates.length === 0}>
                  <SelectTrigger className="w-full">
                    <SelectValue placeholder={filteredTemplates.length === 0 ? "暂无可用模板" : "选择模板"} />
                  </SelectTrigger>
                  <SelectContent>
                    {templateItems.map((t) => <SelectItem key={t.value} value={t.value}>{t.label}</SelectItem>)}
                  </SelectContent>
                </Select>
              </div>
            </div>
            {convertUrl && (
              <div className="space-y-2">
                <Label>生成的 URL</Label>
                <div className="flex gap-2">
                  <Input readOnly value={convertUrl} className="font-mono text-xs" />
                  <Button variant="outline" size="icon" aria-label="复制 URL" onClick={copyUrl}><Copy /></Button>
                </div>
              </div>
            )}
          </CardContent>
        </Card>

        <Tabs defaultValue="preview">
          <TabsList>
            <TabsTrigger value="preview">转换预览</TabsTrigger>
            <TabsTrigger value="template">模板内容</TabsTrigger>
          </TabsList>
          <TabsContent value="preview">
            <Card>
              <CardHeader className="flex flex-row items-center justify-between">
                <CardTitle className="text-base">预览</CardTitle>
                {loading && <Badge variant="outline">加载中…</Badge>}
              </CardHeader>
              <CardContent>
                <pre className="max-h-96 overflow-auto rounded-md bg-muted p-3 text-xs font-mono whitespace-pre-wrap">
                  {(previewPath && preview) || "输入订阅 URL 以查看预览"}
                </pre>
              </CardContent>
            </Card>
          </TabsContent>
          <TabsContent value="template">
            <Card>
              <CardHeader><CardTitle className="text-base">模板内容</CardTitle></CardHeader>
              <CardContent>
                <pre className="max-h-96 overflow-auto rounded-md bg-muted p-3 text-xs font-mono whitespace-pre-wrap">
                  {templateContent || "选择模板以查看其内容"}
                </pre>
              </CardContent>
            </Card>
          </TabsContent>
        </Tabs>

        <div className="text-center text-xs text-muted-foreground">
          Powered by <a href="/" className="inline-flex items-center gap-1 text-primary hover:underline">RuleFlow <ExternalLink className="size-3" /></a>
        </div>
      </div>
    </div>
  );
}
