import {
  LayoutDashboard,
  Rss,
  Server,
  BookOpen,
  FileCode2,
  ShieldCheck,
  ScrollText,
  CloudUpload,
  type LucideIcon,
} from "lucide-react";

export interface NavItem {
  label: string;
  href: string;
  icon: LucideIcon;
}

// 侧边栏导航；面包屑也按这里的 label 显示当前页面
export const NAV_ITEMS: NavItem[] = [
  { label: "概览", href: "/dashboard", icon: LayoutDashboard },
  { label: "订阅源", href: "/subscriptions", icon: Rss },
  { label: "节点", href: "/nodes", icon: Server },
  { label: "规则源", href: "/rule-sources", icon: BookOpen },
  { label: "配置模板", href: "/templates", icon: FileCode2 },
  { label: "配置策略", href: "/configs", icon: ShieldCheck },
  { label: "访问日志", href: "/config-access-logs", icon: ScrollText },
  { label: "数据备份", href: "/backup", icon: CloudUpload },
];

export function isNavActive(pathname: string, href: string) {
  if (href === "/dashboard") return pathname === "/" || pathname === "/dashboard";
  return pathname.startsWith(href);
}

export function currentNavItem(pathname: string) {
  return NAV_ITEMS.find((item) => isNavActive(pathname, item.href));
}
