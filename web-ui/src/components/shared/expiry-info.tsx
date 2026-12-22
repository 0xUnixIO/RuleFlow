import { useEffect, useState } from "react";
import { CalendarClock } from "lucide-react";
import { cn } from "@/lib/utils";
import type { Subscription } from "@/types";

const DAY_MS = 24 * 60 * 60 * 1000;

/** 当前时间，每分钟更新一次；渲染时不直接调用 Date.now()，保持组件纯净。 */
function useNow(intervalMs = 60_000) {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), intervalMs);
    return () => clearInterval(timer);
  }, [intervalMs]);
  return now;
}

/** 订阅到期日与剩余天数：7 天内到期标橙，已过期标红。 */
export function ExpiryInfo({ sub }: { sub: Subscription }) {
  const now = useNow();
  if (!sub.userinfo?.expire) return null;

  const expireDate = new Date(sub.userinfo.expire * 1000);
  const diffDays = Math.ceil((expireDate.getTime() - now) / DAY_MS);
  const dateStr = expireDate.toLocaleDateString("zh-CN", {
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
  });

  const expired = diffDays <= 0;
  const soon = !expired && diffDays <= 7;

  return (
    <div
      className={cn(
        "flex items-center gap-1.5 text-xs",
        expired ? "font-medium text-red-400" : soon ? "text-orange-400" : "text-muted-foreground",
      )}
    >
      <CalendarClock className="size-3 shrink-0" />
      <span>{expired ? `已过期 (${dateStr})` : `${dateStr}，剩余 ${diffDays} 天`}</span>
    </div>
  );
}
