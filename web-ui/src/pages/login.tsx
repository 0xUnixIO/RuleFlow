import { useEffect } from "react";
import { useSearchParams } from "react-router";
import { Card, CardContent, CardHeader, CardTitle, CardDescription } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Button } from "@/components/ui/button";
import { AlertCircle } from "lucide-react";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { PasswordInput } from "@/components/shared/password-input";

export default function LoginPage() {
  const [searchParams] = useSearchParams();
  const nextUrl = searchParams.get("next") || "/dashboard";
  const hasError = searchParams.get("error") === "1";


  // 检查是否需要首次初始化，若是则跳转到 setup 页面
  useEffect(() => {
    fetch("/api/setup/status", { credentials: "include" })
      .then((res) => res.json())
      .then((json) => {
        if (json?.data?.setup_required === true) {
          window.location.href = "/setup";
        }
      })
      .catch(() => {
        // 请求失败时静默忽略，保持在登录页
      });
  }, []);

  return (
    <div className="flex min-h-screen items-center justify-center bg-background p-4">
      <div className="w-full max-w-sm">
        {/* Branding */}
        <div className="mb-8 flex flex-col items-center gap-3">
          <div className="flex size-12 items-center justify-center rounded-xl bg-primary text-primary-foreground shadow-lg">
            <svg viewBox="0 0 20 20" fill="none" className="size-6">
              <circle cx="6" cy="5" r="2" fill="currentColor"/>
              <path d="M6 7v3q0 2 2 3l4 2" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round"/>
              <path d="M6 10q0 2-1.5 3L3 14" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" opacity="0.5"/>
              <path d="M8 5h5q2 0 3 2l1.5 3" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round"/>
              <circle cx="13" cy="16" r="1.6" fill="currentColor"/>
              <circle cx="3" cy="15.5" r="1.3" fill="currentColor" opacity="0.5"/>
              <circle cx="18" cy="11" r="1.6" fill="currentColor"/>
            </svg>
          </div>
          <div className="text-center">
            <h1 className="font-heading text-2xl font-bold tracking-tight text-foreground">
              RuleFlow
            </h1>
            <p className="mt-1 text-sm text-muted-foreground">
              代理订阅管理平台
            </p>
          </div>
        </div>

        {/* Login card */}
        <Card>
          <CardHeader>
            <CardTitle>登录</CardTitle>
            <CardDescription>
              输入凭据以访问管理后台。
            </CardDescription>
          </CardHeader>
          <CardContent>
            {hasError && (
              <Alert variant="destructive" className="mb-4">
                <AlertCircle />
                <AlertDescription>用户名或密码错误，请重试。</AlertDescription>
              </Alert>
            )}

            <form method="POST" action="/login" className="flex flex-col gap-4">
              <input type="hidden" name="next" value={nextUrl} />

              {/* Username */}
              <div className="flex flex-col gap-2">
                <Label htmlFor="username">用户名</Label>
                <Input
                  id="username"
                  name="username"
                  type="text"
                  placeholder="请输入用户名"
                  required
                  autoFocus
                  autoComplete="username"
                />
              </div>

              {/* Password */}
              <div className="flex flex-col gap-2">
                <Label htmlFor="password">密码</Label>
                <PasswordInput
                  id="password"
                  name="password"
                  placeholder="请输入密码"
                  required
                  autoComplete="current-password"
                />
              </div>

              <Button type="submit" className="w-full">
                登录
              </Button>
            </form>
          </CardContent>
        </Card>

        <p className="mt-6 text-center text-xs text-muted-foreground/60">
          会话通过 HTTP-only Cookie 安全保持
        </p>
      </div>
    </div>
  );
}
