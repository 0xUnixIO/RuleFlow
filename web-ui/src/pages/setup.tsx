import { useState } from "react";
import { Card, CardContent, CardHeader, CardTitle, CardDescription } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Field, FieldGroup, FieldLabel } from "@/components/ui/field";
import { AuthLayout } from "@/components/layout/auth-layout";
import { Button } from "@/components/ui/button";
import { AlertCircle, Shuffle } from "lucide-react";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { PasswordInput } from "@/components/shared/password-input";

function generatePassword(): string {
  const chars = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghjkmnpqrstuvwxyz23456789!@#$%&*";
  const bytes = crypto.getRandomValues(new Uint8Array(16));
  return Array.from(bytes, (b) => chars[b % chars.length]).join("");
}

export default function SetupPage() {
  const [showPassword, setShowPassword] = useState(false);
  const [showConfirm, setShowConfirm] = useState(false);
  const [password, setPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  function handleRandomPassword() {
    const p = generatePassword();
    setPassword(p);
    setConfirmPassword(p);
    setShowPassword(true);
    setShowConfirm(true);
  }

  async function handleSubmit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setError(null);

    const form = e.currentTarget;
    const username = (form.elements.namedItem("username") as HTMLInputElement).value.trim();

    if (password !== confirmPassword) {
      setError("两次输入的密码不一致。");
      return;
    }

    setLoading(true);
    try {
      const res = await fetch("/api/setup", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ username, password }),
      });
      const json = await res.json();
      if (res.ok && json.success) {
        window.location.href = "/login";
      } else {
        setError(json.message || json.error || "初始化失败，请重试。");
      }
    } catch {
      setError("网络错误，请检查连接。");
    } finally {
      setLoading(false);
    }
  }

  return (
    <AuthLayout>
        {/* Setup card */}
        <Card>
          <CardHeader>
            <CardTitle>初始化设置</CardTitle>
            <CardDescription>
              创建管理员账户以开始使用。
            </CardDescription>
          </CardHeader>
          <CardContent>
            {error && (
              <Alert variant="destructive" className="mb-4">
                <AlertCircle />
                <AlertDescription>{error}</AlertDescription>
              </Alert>
            )}

            <form onSubmit={handleSubmit} >
              <FieldGroup>
              {/* Username */}
              <Field>
                <FieldLabel htmlFor="username">用户名</FieldLabel>
                <Input
                  id="username"
                  name="username"
                  type="text"
                  defaultValue="admin"
                  required
                  autoFocus
                  autoComplete="username"
                />
              </Field>

              {/* Password */}
              <Field>
                <div className="flex items-center justify-between">
                  <FieldLabel htmlFor="password">密码</FieldLabel>
                  <Button type="button" variant="ghost" size="xs" tabIndex={-1} onClick={handleRandomPassword}>
                    <Shuffle data-icon="inline-start" />
                    随机生成
                  </Button>
                </div>
                <PasswordInput
                  visible={showPassword}
                  onVisibleChange={setShowPassword}
                  id="password"
                  name="password"
                  placeholder="设置密码"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  required
                  autoComplete="new-password"
                />
              </Field>

              {/* Confirm Password */}
              <Field>
                <FieldLabel htmlFor="confirmPassword">确认密码</FieldLabel>
                <PasswordInput
                  visible={showConfirm}
                  onVisibleChange={setShowConfirm}
                  id="confirmPassword"
                  name="confirmPassword"
                  placeholder="再次输入密码"
                  value={confirmPassword}
                  onChange={(e) => setConfirmPassword(e.target.value)}
                  required
                  autoComplete="new-password"
                />
              </Field>

              <Button type="submit" className="w-full" disabled={loading}>
                {loading ? "创建中..." : "创建账户"}
              </Button>
              </FieldGroup>
            </form>
          </CardContent>
        </Card>

    </AuthLayout>
  );
}
