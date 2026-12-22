import { useState, useCallback, useEffect } from "react";
import { Outlet, Link, useLocation } from "react-router";
import { toast } from "sonner";
import { Toaster } from "@/components/ui/sonner";
import { Button } from "@/components/ui/button";
import { ScrollArea } from "@/components/ui/scroll-area";
import { Separator } from "@/components/ui/separator";
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { post } from "@/lib/api";
import { cn } from "@/lib/utils";
import {
  LayoutDashboard,
  Rss,
  Server,
  BookOpen,
  FileCode2,
  ShieldCheck,
  ScrollText,
  CloudUpload,
  RefreshCw,
  PanelLeft,
  X,
} from "lucide-react";

// 仓库地址（左侧底部 GitHub 链接）
const GITHUB_URL = "https://github.com/0xUnixIO/RuleFlow";

// GitHub 图标（lucide-react 已移除品牌图标，故内联 SVG）
function GithubIcon({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 24 24" fill="currentColor" className={className} aria-hidden="true">
      <path d="M12 .5C5.37.5 0 5.87 0 12.5c0 5.3 3.44 9.8 8.21 11.39.6.11.82-.26.82-.58v-2.03c-3.34.73-4.04-1.61-4.04-1.61-.55-1.39-1.34-1.76-1.34-1.76-1.09-.75.08-.73.08-.73 1.21.09 1.84 1.24 1.84 1.24 1.07 1.84 2.81 1.31 3.5 1 .11-.78.42-1.31.76-1.61-2.67-.3-5.47-1.34-5.47-5.95 0-1.31.47-2.39 1.24-3.23-.12-.3-.54-1.52.12-3.17 0 0 1.01-.32 3.3 1.23a11.5 11.5 0 0 1 3-.4c1.02 0 2.05.14 3 .4 2.29-1.55 3.3-1.23 3.3-1.23.66 1.65.24 2.87.12 3.17.77.84 1.24 1.92 1.24 3.23 0 4.62-2.81 5.64-5.49 5.94.43.37.81 1.1.81 2.22v3.29c0 .32.22.7.83.58A12.01 12.01 0 0 0 24 12.5C24 5.87 18.63.5 12 .5z" />
    </svg>
  );
}

interface NavItem {
  label: string;
  href: string;
  icon: React.ElementType;
}

const navItems: NavItem[] = [
  { label: "概览", href: "/dashboard", icon: LayoutDashboard },
  { label: "订阅源", href: "/subscriptions", icon: Rss },
  { label: "节点", href: "/nodes", icon: Server },
  { label: "规则源", href: "/rule-sources", icon: BookOpen },
  { label: "配置模板", href: "/templates", icon: FileCode2 },
  { label: "配置策略", href: "/configs", icon: ShieldCheck },
  { label: "访问日志", href: "/config-access-logs", icon: ScrollText },
  { label: "数据备份", href: "/backup", icon: CloudUpload },
];

export default function AppShell() {
  const location = useLocation();
  const [sidebarOpen, setSidebarOpen] = useState(false);
  const [refreshing, setRefreshing] = useState(false);
  const [version, setVersion] = useState<string>("");
  const [checking, setChecking] = useState(false);

  // 挂载时拉取当前版本号（后端 /version 返回裸 JSON {"version":"..."}）
  useEffect(() => {
    fetch("/version", { credentials: "include" })
      .then((res) => (res.ok ? res.json() : null))
      .then((data: { version?: string } | null) => {
        if (data?.version) setVersion(data.version);
      })
      .catch(() => {
        /* 忽略版本拉取失败 */
      });
  }, []);

  // 检查更新：对比 GitHub 最新 Release
  const handleCheckUpdate = useCallback(async () => {
    setChecking(true);
    try {
      const res = await fetch(
        "https://api.github.com/repos/0xUnixIO/RuleFlow/releases/latest"
      );
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      const data = (await res.json()) as { tag_name?: string; html_url?: string };
      const latest = data.tag_name;
      if (!latest) throw new Error("未获取到最新版本");

      const normalize = (v: string) => v.replace(/^v/, "");
      if (version && normalize(latest) === normalize(version)) {
        toast.success(`已是最新版本 ${version}`);
      } else {
        toast.info(`发现新版本 ${latest}`, {
          description: `当前版本 ${version || "未知"}`,
          action: {
            label: "查看",
            onClick: () => window.open(data.html_url || GITHUB_URL, "_blank"),
          },
        });
      }
    } catch (err) {
      toast.error(err instanceof Error ? `检查更新失败：${err.message}` : "检查更新失败");
    } finally {
      setChecking(false);
    }
  }, [version]);

  const handleRefreshCache = useCallback(async () => {
    setRefreshing(true);
    try {
      await post("/api/cache/policies/clear");
      toast.success("Cache 已成功清除");
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "清除 Cache 失败");
    } finally {
      setRefreshing(false);
    }
  }, []);

  const isActive = (href: string) => {
    if (href === "/dashboard") {
      return location.pathname === "/" || location.pathname === "/dashboard";
    }
    return location.pathname.startsWith(href);
  };

  return (
    <TooltipProvider>
      <div className="flex h-screen overflow-hidden bg-background">
        {/* Mobile overlay */}
        {sidebarOpen && (
          <div
            className="fixed inset-0 z-40 bg-black/60 backdrop-blur-xs lg:hidden"
            onClick={() => setSidebarOpen(false)}
          />
        )}

        {/* Sidebar */}
        <aside
          className={cn(
            "fixed inset-y-0 left-0 z-50 flex w-60 flex-col border-r border-sidebar-border bg-sidebar text-sidebar-foreground transition-transform duration-200 lg:static lg:translate-x-0",
            sidebarOpen ? "translate-x-0" : "-translate-x-full"
          )}
        >
          {/* Logo / brand */}
          <div className="flex h-14 items-center justify-between px-4">
            <Link
              to="/dashboard"
              className="flex items-center gap-2.5 font-heading text-base font-semibold tracking-tight text-sidebar-foreground"
            >
              <div className="flex size-7 items-center justify-center rounded-md bg-primary text-primary-foreground">
                <svg viewBox="0 0 20 20" fill="none" className="size-4">
                  <circle cx="6" cy="5" r="2" fill="currentColor"/>
                  <path d="M6 7v3q0 2 2 3l4 2" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round"/>
                  <path d="M6 10q0 2-1.5 3L3 14" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" opacity="0.5"/>
                  <path d="M8 5h5q2 0 3 2l1.5 3" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round"/>
                  <circle cx="13" cy="16" r="1.6" fill="currentColor"/>
                  <circle cx="3" cy="15.5" r="1.3" fill="currentColor" opacity="0.5"/>
                  <circle cx="18" cy="11" r="1.6" fill="currentColor"/>
                </svg>
              </div>
              RuleFlow
            </Link>
            <Button
              variant="ghost"
              size="icon-sm"
              className="lg:hidden text-sidebar-foreground"
              onClick={() => setSidebarOpen(false)}
            >
              <X className="size-4" />
              <span className="sr-only">关闭侧边栏</span>
            </Button>
          </div>

          <Separator className="bg-sidebar-border" />

          {/* Navigation */}
          <ScrollArea className="flex-1 px-3 py-3">
            <div className="mb-2 px-2 text-[0.65rem] font-semibold uppercase tracking-widest text-sidebar-foreground/50">
              工作区
            </div>
            <nav className="flex flex-col gap-0.5">
              {navItems.map((item) => {
                const active = isActive(item.href);
                const Icon = item.icon;
                return (
                  <Tooltip key={item.href}>
                    <TooltipTrigger
                      render={
                        <Link
                          to={item.href}
                          onClick={() => setSidebarOpen(false)}
                          className={cn(
                            "group flex items-center gap-2.5 rounded-lg px-2.5 py-1.5 text-sm font-medium transition-colors",
                            active
                              ? "bg-sidebar-accent text-sidebar-accent-foreground"
                              : "text-sidebar-foreground/70 hover:bg-sidebar-accent/50 hover:text-sidebar-accent-foreground"
                          )}
                        />
                      }
                    >
                      <Icon
                        className={cn(
                          "size-4 shrink-0",
                          active
                            ? "text-sidebar-primary"
                            : "text-sidebar-foreground/50 group-hover:text-sidebar-foreground/70"
                        )}
                      />
                      {item.label}
                    </TooltipTrigger>
                    <TooltipContent side="right" className="lg:hidden">
                      {item.label}
                    </TooltipContent>
                  </Tooltip>
                );
              })}
            </nav>
          </ScrollArea>

          <Separator className="bg-sidebar-border" />

          {/* Sidebar footer */}
          <div className="flex flex-col gap-2 p-3">
            <Button
              variant="outline"
              size="sm"
              className="w-full justify-start gap-2 border-sidebar-border text-sidebar-foreground/70 hover:bg-sidebar-accent hover:text-sidebar-accent-foreground"
              onClick={handleRefreshCache}
              disabled={refreshing}
            >
              <RefreshCw
                className={cn("size-3.5", refreshing && "animate-spin")}
              />
              {refreshing ? "清理中…" : "刷新缓存"}
            </Button>

            <Button
              variant="outline"
              size="sm"
              className="w-full justify-start gap-2 border-sidebar-border text-sidebar-foreground/70 hover:bg-sidebar-accent hover:text-sidebar-accent-foreground"
              onClick={handleCheckUpdate}
              disabled={checking}
            >
              <RefreshCw
                className={cn("size-3.5", checking && "animate-spin")}
              />
              {checking ? "检查中…" : "检查更新"}
            </Button>

            {/* GitHub 链接与版本号 */}
            <div className="flex items-center justify-between px-1 pt-1">
              <a
                href={GITHUB_URL}
                target="_blank"
                rel="noreferrer noopener"
                className="flex items-center gap-1.5 text-xs text-sidebar-foreground/60 transition-colors hover:text-sidebar-foreground"
              >
                <GithubIcon className="size-3.5" />
                GitHub
              </a>
              {version && (
                <span className="font-mono text-[0.7rem] text-sidebar-foreground/40">
                  {version}
                </span>
              )}
            </div>
          </div>
        </aside>

        {/* Main content area */}
        <div className="flex flex-1 flex-col overflow-hidden">
          {/* Top bar (mobile) */}
          <header className="flex h-14 items-center gap-3 border-b border-border px-4 lg:hidden">
            <Button
              variant="ghost"
              size="icon-sm"
              onClick={() => setSidebarOpen(true)}
            >
              <PanelLeft className="size-4" />
              <span className="sr-only">打开侧边栏</span>
            </Button>
            <span className="font-heading text-sm font-semibold tracking-tight">
              RuleFlow
            </span>
          </header>

          {/* Page content */}
          <main className="flex-1 overflow-y-auto">
            <Outlet />
          </main>
        </div>

        <Toaster theme="dark" position="bottom-right" richColors closeButton />
      </div>
    </TooltipProvider>
  );
}
