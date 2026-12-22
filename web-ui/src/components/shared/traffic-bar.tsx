import { Progress, ProgressLabel } from "@/components/ui/progress";
import { cn } from "@/lib/utils";
import type { Subscription } from "@/types";

export function formatBytes(bytes: number): string {
  if (bytes === 0) return "0 B";
  const units = ["B", "KB", "MB", "GB", "TB"];
  const i = Math.floor(Math.log(bytes) / Math.log(1024));
  return `${(bytes / 1024 ** i).toFixed(i > 1 ? 1 : 0)} ${units[i]}`;
}

/** 订阅流量用量：超过 80% 标橙。没有流量信息时不渲染。 */
export function TrafficBar({ sub }: { sub: Subscription }) {
  if (!sub.userinfo || sub.userinfo.total <= 0) return null;

  const { upload, download, total } = sub.userinfo;
  const used = upload + download;
  const pct = Math.min((used / total) * 100, 100);
  const high = pct > 80;

  return (
    <Progress
      value={pct}
      className={cn(
        "gap-1.5",
        high ? "**:data-[slot=progress-indicator]:bg-orange-500" : "**:data-[slot=progress-indicator]:bg-emerald-500",
      )}
    >
      <ProgressLabel className="text-xs font-normal text-muted-foreground">
        {formatBytes(used)} / {formatBytes(total)}
      </ProgressLabel>
      <span className={cn("ml-auto text-xs tabular-nums", high ? "font-medium text-orange-400" : "text-muted-foreground")}>
        {pct.toFixed(1)}%
      </span>
    </Progress>
  );
}
