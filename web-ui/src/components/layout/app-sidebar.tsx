import { useCallback, useEffect, useState } from "react";
import { Link, useLocation } from "react-router";
import { toast } from "sonner";
import { RefreshCw, CloudDownload } from "lucide-react";
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuBadge,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarRail,
  useSidebar,
} from "@/components/ui/sidebar";
import { Spinner } from "@/components/ui/spinner";
import { post } from "@/lib/api";
import { LogoMark } from "@/components/shared/logo";
import { NAV_ITEMS, isNavActive } from "./nav";

// 仓库地址（侧边栏底部 GitHub 链接）
const GITHUB_URL = "https://github.com/0xUnixIO/RuleFlow";

// GitHub 图标（lucide-react 已移除品牌图标，故内联 SVG）
function GithubIcon(props: React.ComponentProps<"svg">) {
  return (
    <svg viewBox="0 0 24 24" fill="currentColor" aria-hidden="true" {...props}>
      <path d="M12 .5C5.37.5 0 5.87 0 12.5c0 5.3 3.44 9.8 8.21 11.39.6.11.82-.26.82-.58v-2.03c-3.34.73-4.04-1.61-4.04-1.61-.55-1.39-1.34-1.76-1.34-1.76-1.09-.75.08-.73.08-.73 1.21.09 1.84 1.24 1.84 1.24 1.07 1.84 2.81 1.31 3.5 1 .11-.78.42-1.31.76-1.61-2.67-.3-5.47-1.34-5.47-5.95 0-1.31.47-2.39 1.24-3.23-.12-.3-.54-1.52.12-3.17 0 0 1.01-.32 3.3 1.23a11.5 11.5 0 0 1 3-.4c1.02 0 2.05.14 3 .4 2.29-1.55 3.3-1.23 3.3-1.23.66 1.65.24 2.87.12 3.17.77.84 1.24 1.92 1.24 3.23 0 4.62-2.81 5.64-5.49 5.94.43.37.81 1.1.81 2.22v3.29c0 .32.22.7.83.58A12.01 12.01 0 0 0 24 12.5C24 5.87 18.63.5 12 .5z" />
    </svg>
  );
}

export function AppSidebar() {
  const { pathname } = useLocation();
  const { isMobile, setOpenMobile } = useSidebar();
  const [version, setVersion] = useState("");
  const [refreshing, setRefreshing] = useState(false);
  const [checking, setChecking] = useState(false);

  // 手机上点导航后收起抽屉
  const closeOnMobile = () => {
    if (isMobile) setOpenMobile(false);
  };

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

  const handleRefreshCache = useCallback(async () => {
    setRefreshing(true);
    try {
      await post("/api/cache/policies/clear");
      toast.success("缓存已清除");
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "清除缓存失败");
    } finally {
      setRefreshing(false);
    }
  }, []);

  // 检查更新：对比 GitHub 最新 Release
  const handleCheckUpdate = useCallback(async () => {
    setChecking(true);
    try {
      const res = await fetch("https://api.github.com/repos/0xUnixIO/RuleFlow/releases/latest");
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

  return (
    <Sidebar collapsible="icon" variant="inset">
      <SidebarHeader>
        <SidebarMenu>
          <SidebarMenuItem>
            <SidebarMenuButton size="lg" tooltip="RuleFlow" render={<Link to="/dashboard" onClick={closeOnMobile} />}>
              <div className="flex aspect-square size-8 items-center justify-center rounded-lg bg-sidebar-primary text-sidebar-primary-foreground">
                <LogoMark />
              </div>
              <div className="grid flex-1 text-left leading-tight">
                <span className="truncate font-heading font-semibold">RuleFlow</span>
                <span className="truncate text-xs text-sidebar-foreground/60">订阅与规则管理</span>
              </div>
            </SidebarMenuButton>
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarHeader>

      <SidebarContent>
        <SidebarGroup>
          <SidebarGroupLabel>工作区</SidebarGroupLabel>
          <SidebarGroupContent>
            <SidebarMenu>
              {NAV_ITEMS.map((item) => (
                <SidebarMenuItem key={item.href}>
                  <SidebarMenuButton
                    isActive={isNavActive(pathname, item.href)}
                    tooltip={item.label}
                    render={<Link to={item.href} onClick={closeOnMobile} />}
                  >
                    <item.icon />
                    <span>{item.label}</span>
                  </SidebarMenuButton>
                </SidebarMenuItem>
              ))}
            </SidebarMenu>
          </SidebarGroupContent>
        </SidebarGroup>
      </SidebarContent>

      <SidebarFooter>
        <SidebarMenu>
          <SidebarMenuItem>
            <SidebarMenuButton tooltip="刷新缓存" onClick={handleRefreshCache} disabled={refreshing}>
              {refreshing ? <Spinner /> : <RefreshCw />}
              <span>{refreshing ? "清理中…" : "刷新缓存"}</span>
            </SidebarMenuButton>
          </SidebarMenuItem>
          <SidebarMenuItem>
            <SidebarMenuButton tooltip="检查更新" onClick={handleCheckUpdate} disabled={checking}>
              {checking ? <Spinner /> : <CloudDownload />}
              <span>{checking ? "检查中…" : "检查更新"}</span>
            </SidebarMenuButton>
          </SidebarMenuItem>
          <SidebarMenuItem>
            <SidebarMenuButton
              tooltip="GitHub"
              render={<a href={GITHUB_URL} target="_blank" rel="noreferrer noopener" />}
            >
              <GithubIcon />
              <span>GitHub</span>
            </SidebarMenuButton>
            {version && <SidebarMenuBadge className="font-mono text-sidebar-foreground/50">{version}</SidebarMenuBadge>}
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarFooter>
      <SidebarRail aria-label="切换侧边栏" title="切换侧边栏" />
    </Sidebar>
  );
}
