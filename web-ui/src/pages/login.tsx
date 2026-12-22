import { useEffect } from "react";
import { useSearchParams } from "react-router";
import { Card, CardContent, CardHeader, CardTitle, CardDescription } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Field, FieldGroup, FieldLabel } from "@/components/ui/field";
import { AuthLayout } from "@/components/layout/auth-layout";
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
    <AuthLayout>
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

            <form method="POST" action="/login">
              <FieldGroup>
              <input type="hidden" name="next" value={nextUrl} />

              {/* Username */}
              <Field>
                <FieldLabel htmlFor="username">用户名</FieldLabel>
                <Input
                  id="username"
                  name="username"
                  type="text"
                  placeholder="请输入用户名"
                  required
                  autoFocus
                  autoComplete="username"
                />
              </Field>

              {/* Password */}
              <Field>
                <FieldLabel htmlFor="password">密码</FieldLabel>
                <PasswordInput
                  id="password"
                  name="password"
                  placeholder="请输入密码"
                  required
                  autoComplete="current-password"
                />
              </Field>

              <Button type="submit" className="w-full">
                登录
              </Button>
              </FieldGroup>
            </form>
          </CardContent>
        </Card>

    </AuthLayout>
  );
}
