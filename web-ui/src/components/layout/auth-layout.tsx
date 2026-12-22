import { LogoMark } from "@/components/shared/logo";

// 登录 / 初始化页的居中布局：品牌标识 + 表单卡片
export function AuthLayout({ children }: { children: React.ReactNode }) {
  return (
    <div className="flex min-h-svh items-center justify-center bg-background p-4">
      <div className="flex w-full max-w-sm flex-col gap-6">
        <div className="flex flex-col items-center gap-3">
          <div className="flex size-12 items-center justify-center rounded-xl bg-primary text-primary-foreground shadow-lg">
            <LogoMark className="size-6" />
          </div>
          <div className="text-center">
            <h1 className="font-heading text-2xl font-bold tracking-tight">RuleFlow</h1>
            <p className="mt-1 text-sm text-muted-foreground">订阅与规则管理</p>
          </div>
        </div>
        {children}
        <p className="text-center text-xs text-muted-foreground/60">会话通过 HTTP-only Cookie 安全保持</p>
      </div>
    </div>
  );
}
