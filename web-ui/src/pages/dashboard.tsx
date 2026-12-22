import { useMemo } from "react";
import { Link } from "react-router";
import { useQuery } from "@tanstack/react-query";
import { get } from "@/lib/api";
import type { Subscription, NodeStats, ConfigPolicy, Template } from "@/types";
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardFooter,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Page, PageHeader } from "@/components/layout/page-header";
import { EmptyState } from "@/components/shared/empty-state";
import { TrafficBar } from "@/components/shared/traffic-bar";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { ExpiryInfo } from "@/components/shared/expiry-info";
import {
  Rss,
  Server,
  ShieldCheck,
  FileCode2,
  ArrowRight,
  AlertCircle,
  Clock,
} from "lucide-react";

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

function subscriptionHealth(
  sub: Subscription,
): { label: string; color: string; dotClass: string } {
  if (sub.last_fetch_error) {
    return { label: "异常", color: "text-red-400", dotClass: "bg-red-400" };
  }
  if (sub.last_fetched_at) {
    const age = Date.now() - new Date(sub.last_fetched_at).getTime();
    if (age > 24 * 60 * 60 * 1000) {
      return { label: "过期", color: "text-yellow-400", dotClass: "bg-yellow-400" };
    }
  }
  return { label: "正常", color: "text-emerald-400", dotClass: "bg-emerald-400" };
}

const PROTOCOL_COLORS: Record<string, string> = {
  vless: "bg-indigo-500",
  ss: "bg-emerald-500",
  ssr: "bg-teal-500",
  wireguard: "bg-orange-500",
  tailscale: "bg-sky-500",
  nyx: "bg-violet-500",
  tsubasa: "bg-cyan-500",
  hysteria: "bg-pink-500",
  hysteria2: "bg-rose-500",
  tuic: "bg-amber-500",
};

function protocolColor(proto: string): string {
  return PROTOCOL_COLORS[proto.toLowerCase()] ?? "bg-muted-foreground";
}

// ---------------------------------------------------------------------------
// Sub-components
// ---------------------------------------------------------------------------

function StatsCard({
  title,
  icon: Icon,
  value,
  subtitle,
}: {
  title: string;
  icon: React.ElementType;
  value: string;
  subtitle: string;
}) {
  return (
    <Card className="@container/card">
      <CardHeader>
        <CardDescription>{title}</CardDescription>
        <CardTitle className="font-heading text-2xl font-semibold tabular-nums @[250px]/card:text-3xl">{value}</CardTitle>
        <CardAction>
          <div className="flex size-8 items-center justify-center rounded-lg bg-muted text-muted-foreground">
            <Icon className="size-4" />
          </div>
        </CardAction>
      </CardHeader>
      <CardFooter className="text-sm text-muted-foreground">{subtitle}</CardFooter>
    </Card>
  );
}

function ProtocolBar({
  byProtocol,
  total,
}: {
  byProtocol: Record<string, number>;
  total: number;
}) {
  const sorted = useMemo(
    () => Object.entries(byProtocol).sort(([, a], [, b]) => b - a),
    [byProtocol],
  );

  if (sorted.length === 0) {
    return <p className="text-sm text-muted-foreground">暂无协议数据</p>;
  }

  return (
    <div className="flex flex-col gap-3">
      {/* 分段条：各协议占比 */}
      <div className="flex h-2.5 overflow-hidden rounded-full bg-muted">
        {sorted.map(([proto, count]) => (
          <div
            key={proto}
            className={`${protocolColor(proto)} transition-all`}
            style={{ width: `${total > 0 ? (count / total) * 100 : 0}%` }}
          />
        ))}
      </div>
      <div className="flex flex-wrap gap-1.5">
        {sorted.map(([proto, count]) => (
          <Badge key={proto} variant="secondary">
            <span className={`inline-block size-2 rounded-full ${protocolColor(proto)}`} />
            {proto}
            <span className="font-medium text-foreground">{count}</span>
          </Badge>
        ))}
      </div>
    </div>
  );
}

function SubscriptionHealthCard({ sub }: { sub: Subscription }) {
  const health = subscriptionHealth(sub);

  return (
    <Card>
      <CardHeader>
        <CardTitle className="truncate">{sub.name}</CardTitle>
        <CardDescription className="flex items-center gap-4">
          <span className={`flex items-center gap-1.5 ${health.color}`}>
            <span className={`inline-block size-1.5 rounded-full ${health.dotClass}`} />
            {health.label}
          </span>
          <span className="flex items-center gap-1">
            <Server className="size-3" />
            {sub.node_count} 个节点
          </span>
          <span className="flex items-center gap-1">
            <Clock className="size-3" />
            {relativeTime(sub.last_fetched_at)}
          </span>
        </CardDescription>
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
        <TrafficBar sub={sub} />
        <ExpiryInfo sub={sub} />
      </CardContent>
    </Card>
  );
}

// ---------------------------------------------------------------------------
// Page
// ---------------------------------------------------------------------------

export default function DashboardPage() {
  const { data: subscriptions, isLoading: subsLoading } = useQuery({
    queryKey: ["subscriptions"],
    queryFn: () => get<Subscription[]>("/api/subscriptions"),
    refetchInterval: 30_000,
  });

  const { data: nodeStats, isLoading: nodesLoading } = useQuery({
    queryKey: ["nodes", "stats"],
    queryFn: () => get<NodeStats>("/api/nodes/stats"),
    refetchInterval: 30_000,
  });

  const { data: configPolicies, isLoading: policiesLoading } = useQuery({
    queryKey: ["config-policies"],
    queryFn: () => get<ConfigPolicy[]>("/api/config-policies"),
    refetchInterval: 30_000,
  });

  const { data: templates, isLoading: templatesLoading } = useQuery({
    queryKey: ["templates"],
    queryFn: () => get<Template[]>("/api/templates"),
    refetchInterval: 30_000,
  });

  const statsLoading = subsLoading || nodesLoading || policiesLoading || templatesLoading;

  const enabledSubs = subscriptions?.filter((s) => s.enabled).length ?? 0;
  const enabledPolicies = configPolicies?.filter((p) => p.enabled).length ?? 0;

  return (
    <Page>
      <PageHeader title="概览" description="订阅、节点和策略的运行状态" />

      {/* Stats cards */}
      {statsLoading ? (
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
          {Array.from({ length: 4 }).map((_, i) => (
            <Skeleton key={i} className="h-32 rounded-xl" />
          ))}
        </div>
      ) : (
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
          <StatsCard
            title="订阅源"
            icon={Rss}
            value={`${enabledSubs} / ${subscriptions?.length ?? 0}`}
            subtitle={`${enabledSubs} 个已启用`}
          />
          <StatsCard
            title="节点"
            icon={Server}
            value={`${nodeStats?.enabled ?? 0} / ${nodeStats?.total ?? 0}`}
            subtitle={`${(nodeStats?.total ?? 0) - (nodeStats?.enabled ?? 0)} 个已禁用`}
          />
          <StatsCard
            title="配置策略"
            icon={ShieldCheck}
            value={`${enabledPolicies} / ${configPolicies?.length ?? 0}`}
            subtitle={`${enabledPolicies} 个已启用`}
          />
          <StatsCard
            title="模板"
            icon={FileCode2}
            value={String(templates?.length ?? 0)}
            subtitle="模板总数"
          />
        </div>
      )}

      {/* Protocol distribution */}
      <Card>
        <CardHeader>
          <CardTitle>协议分布</CardTitle>
          <CardDescription>所有节点按协议统计</CardDescription>
        </CardHeader>
        <CardContent>
          {nodesLoading ? (
            <Skeleton className="h-12 w-full rounded-md" />
          ) : (
            <ProtocolBar byProtocol={nodeStats?.by_protocol ?? {}} total={nodeStats?.total ?? 0} />
          )}
        </CardContent>
      </Card>

      {/* Subscription health */}
      <section className="flex flex-col gap-3">
        <h2 className="font-heading text-base font-semibold">订阅状态</h2>
        {subsLoading ? (
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
            {Array.from({ length: 3 }).map((_, i) => (
              <Skeleton key={i} className="h-36 rounded-xl" />
            ))}
          </div>
        ) : subscriptions && subscriptions.length > 0 ? (
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
            {subscriptions.map((sub) => (
              <SubscriptionHealthCard key={sub.id} sub={sub} />
            ))}
          </div>
        ) : (
          <EmptyState icon={Rss} title="暂无订阅源" description="添加一个订阅源开始使用。">
            <Button size="sm" render={<Link to="/subscriptions" />}>去添加 <ArrowRight data-icon="inline-end" /></Button>
          </EmptyState>
        )}
      </section>

      {/* Quick links */}
      <section className="flex flex-col gap-3">
        <h2 className="font-heading text-base font-semibold">快捷入口</h2>
        <div className="flex flex-wrap gap-2">
          <Button variant="outline" size="sm" render={<Link to="/converter" />}>
            订阅转换 <ArrowRight data-icon="inline-end" />
          </Button>
          <Button variant="outline" size="sm" render={<Link to="/subscriptions" />}>
            管理订阅 <ArrowRight data-icon="inline-end" />
          </Button>
          <Button variant="outline" size="sm" render={<Link to="/nodes" />}>
            查看节点 <ArrowRight data-icon="inline-end" />
          </Button>
        </div>
      </section>
    </Page>
  );
}
