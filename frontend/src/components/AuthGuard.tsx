"use client";

import React, { useState } from "react";
import { useAuth } from "@/lib/auth-context";
import { useTranslation } from "@/lib/i18n";
import { useSiteSettings } from "@/hooks/useSiteSettings";
import { apiPath } from "@/lib/base-path";
import { User, Lock, Eye, EyeOff, LogIn, UserPlus, BookMarked } from "lucide-react";

export function AuthGuard({ children }: { children: React.ReactNode }) {
  const { user, loading, needsSetup } = useAuth();

  if (loading) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-background">
        <div className="text-muted">Loading...</div>
      </div>
    );
  }

  if (needsSetup) {
    return <SetupPage />;
  }

  if (!user) {
    return <LoginPage />;
  }

  return <>{children}</>;
}

function SetupPage() {
  const { register } = useAuth();
  const t = useTranslation();
  const { siteName, siteIcon } = useSiteSettings();
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [nickname, setNickname] = useState("");
  const [showPassword, setShowPassword] = useState(false);
  const [error, setError] = useState("");
  const [submitting, setSubmitting] = useState(false);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError("");
    setSubmitting(true);
    try {
      await register(username, password, nickname || undefined);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Registration failed");
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="min-h-screen flex items-center justify-center bg-background p-4">
      <div className="w-full max-w-md">
        <div className="text-center mb-8">
          {siteIcon ? (
            <img src={apiPath("/api/site-settings/icon")} alt="Site Icon" className="mx-auto mb-4 h-16 w-16 rounded-xl object-contain" />
          ) : (
            <div className="mx-auto mb-4 flex h-16 w-16 items-center justify-center rounded-xl bg-accent">
              <BookMarked className="h-8 w-8 text-white" />
            </div>
          )}
          <h1 className="text-3xl font-bold text-foreground mb-2">
            {siteName}
          </h1>
          <p className="text-muted">{t.auth?.setupTitle || "Create Admin Account"}</p>
          <p className="text-sm text-muted/70 mt-1">
            {t.auth?.setupDesc || "Set up the first administrator account to get started"}
          </p>
        </div>

        <form onSubmit={handleSubmit} className="space-y-4">
          <div className="relative">
            <label htmlFor="setup-username" className="sr-only">
              {t.auth?.username || "Username"}
            </label>
            <User aria-hidden="true" className="absolute left-3 top-1/2 -translate-y-1/2 w-4 h-4 text-muted" />
            <input
              id="setup-username"
              name="username"
              type="text"
              autoComplete="username"
              spellCheck={false}
              autoCapitalize="none"
              autoCorrect="off"
              enterKeyHint="next"
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              placeholder={t.auth?.username || "Username"}
              className="w-full pl-10 pr-4 py-3 bg-card border border-border rounded-lg text-foreground placeholder:text-muted/50 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent focus:border-accent"
              required
              minLength={3}
              maxLength={32}
            />
          </div>

          <div className="relative">
            <label htmlFor="setup-nickname" className="sr-only">
              {t.auth?.nickname || "Nickname (optional)"}
            </label>
            <User aria-hidden="true" className="absolute left-3 top-1/2 -translate-y-1/2 w-4 h-4 text-muted" />
            <input
              id="setup-nickname"
              name="nickname"
              type="text"
              autoComplete="nickname"
              enterKeyHint="next"
              value={nickname}
              onChange={(e) => setNickname(e.target.value)}
              placeholder={t.auth?.nickname || "Nickname (optional)"}
              className="w-full pl-10 pr-4 py-3 bg-card border border-border rounded-lg text-foreground placeholder:text-muted/50 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent focus:border-accent"
            />
          </div>

          <div className="relative">
            <label htmlFor="setup-password" className="sr-only">
              {t.auth?.password || "Password"}
            </label>
            <Lock aria-hidden="true" className="absolute left-3 top-1/2 -translate-y-1/2 w-4 h-4 text-muted" />
            <input
              id="setup-password"
              name="password"
              type={showPassword ? "text" : "password"}
              autoComplete="new-password"
              enterKeyHint="done"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              placeholder={t.auth?.password || "Password"}
              className="w-full pl-10 pr-12 py-3 bg-card border border-border rounded-lg text-foreground placeholder:text-muted/50 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent focus:border-accent"
              required
              minLength={6}
            />
            <button
              type="button"
              onClick={() => setShowPassword(!showPassword)}
              aria-label={showPassword ? (t.auth?.hidePassword || "Hide password") : (t.auth?.showPassword || "Show password")}
              aria-pressed={showPassword}
              className="absolute right-0 top-1/2 flex h-10 w-10 -translate-y-1/2 items-center justify-center text-muted hover:text-foreground"
            >
              {showPassword ? <EyeOff aria-hidden="true" className="w-4 h-4" /> : <Eye aria-hidden="true" className="w-4 h-4" />}
            </button>
          </div>

          {error && (
            <div role="alert" className="text-red-400 text-sm text-center">{error}</div>
          )}

          <button
            type="submit"
            disabled={submitting}
            className="w-full py-3 bg-accent text-white rounded-lg font-medium hover:bg-accent-hover disabled:opacity-50 flex items-center justify-center gap-2"
          >
            <UserPlus aria-hidden="true" className="w-4 h-4" />
            {submitting ? (t.common.loading) : (t.auth?.createAccount || "Create Account")}
          </button>
        </form>
      </div>
    </div>
  );
}

function LoginPage() {
  const { login, register, registrationMode } = useAuth();
  const t = useTranslation();
  const { siteName, siteIcon } = useSiteSettings();
  const canRegister = registrationMode === "open";
  const [isRegister, setIsRegister] = useState(false);
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [nickname, setNickname] = useState("");
  const [showPassword, setShowPassword] = useState(false);
  const [error, setError] = useState("");
  const [submitting, setSubmitting] = useState(false);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError("");
    setSubmitting(true);
    try {
      if (isRegister) {
        await register(username, password, nickname || undefined);
      } else {
        await login(username, password);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : "Operation failed");
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="min-h-screen flex items-center justify-center bg-background p-4">
      <div className="w-full max-w-md">
        <div className="text-center mb-8">
          {siteIcon ? (
            <img src={apiPath("/api/site-settings/icon")} alt="Site Icon" className="mx-auto mb-4 h-16 w-16 rounded-xl object-contain" />
          ) : (
            <div className="mx-auto mb-4 flex h-16 w-16 items-center justify-center rounded-xl bg-accent">
              <BookMarked className="h-8 w-8 text-white" />
            </div>
          )}
          <h1 className="text-3xl font-bold text-foreground mb-2">
            {siteName}
          </h1>
          <p className="text-muted">
            {isRegister
              ? (t.auth?.registerTitle || "Create Account")
              : (t.auth?.loginTitle || "Sign In")}
          </p>
        </div>

        <form onSubmit={handleSubmit} className="space-y-4">
          <div className="relative">
            <label htmlFor="auth-username" className="sr-only">
              {t.auth?.username || "Username"}
            </label>
            <User aria-hidden="true" className="absolute left-3 top-1/2 -translate-y-1/2 w-4 h-4 text-muted" />
            <input
              id="auth-username"
              name="username"
              type="text"
              autoComplete="username"
              spellCheck={false}
              autoCapitalize="none"
              autoCorrect="off"
              enterKeyHint="next"
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              placeholder={t.auth?.username || "Username"}
              className="w-full pl-10 pr-4 py-3 bg-card border border-border rounded-lg text-foreground placeholder:text-muted/50 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent focus:border-accent"
              required
              minLength={3}
            />
          </div>

          {isRegister && (
            <div className="relative">
              <label htmlFor="auth-nickname" className="sr-only">
                {t.auth?.nickname || "Nickname"}
              </label>
              <User aria-hidden="true" className="absolute left-3 top-1/2 -translate-y-1/2 w-4 h-4 text-muted" />
              <input
                id="auth-nickname"
                name="nickname"
                type="text"
                autoComplete="nickname"
                enterKeyHint="next"
                value={nickname}
                onChange={(e) => setNickname(e.target.value)}
                placeholder={t.auth?.nickname || "Nickname"}
                className="w-full pl-10 pr-4 py-3 bg-card border border-border rounded-lg text-foreground placeholder:text-muted/50 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent focus:border-accent"
              />
            </div>
          )}

          <div className="relative">
            <label htmlFor="auth-password" className="sr-only">
              {t.auth?.password || "Password"}
            </label>
            <Lock aria-hidden="true" className="absolute left-3 top-1/2 -translate-y-1/2 w-4 h-4 text-muted" />
            <input
              id="auth-password"
              name="password"
              type={showPassword ? "text" : "password"}
              autoComplete={isRegister ? "new-password" : "current-password"}
              enterKeyHint="done"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              placeholder={t.auth?.password || "Password"}
              className="w-full pl-10 pr-12 py-3 bg-card border border-border rounded-lg text-foreground placeholder:text-muted/50 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent focus:border-accent"
              required
              minLength={6}
            />
            <button
              type="button"
              onClick={() => setShowPassword(!showPassword)}
              aria-label={showPassword ? (t.auth?.hidePassword || "Hide password") : (t.auth?.showPassword || "Show password")}
              aria-pressed={showPassword}
              className="absolute right-0 top-1/2 flex h-10 w-10 -translate-y-1/2 items-center justify-center text-muted hover:text-foreground"
            >
              {showPassword ? <EyeOff aria-hidden="true" className="w-4 h-4" /> : <Eye aria-hidden="true" className="w-4 h-4" />}
            </button>
          </div>

          {error && (
            <div role="alert" className="text-red-400 text-sm text-center">{error}</div>
          )}

          <button
            type="submit"
            disabled={submitting}
            className="w-full py-3 bg-accent text-white rounded-lg font-medium hover:bg-accent-hover disabled:opacity-50 flex items-center justify-center gap-2"
          >
            {isRegister ? <UserPlus aria-hidden="true" className="w-4 h-4" /> : <LogIn aria-hidden="true" className="w-4 h-4" />}
            {submitting
              ? t.common.loading
              : isRegister
                ? (t.auth?.register || "Register")
                : (t.auth?.login || "Login")}
          </button>
        </form>

        <div className="text-center mt-4">
          {canRegister ? (
            <button
              type="button"
              onClick={() => {
                setIsRegister(!isRegister);
                setError("");
              }}
              className="text-sm text-accent hover:underline"
            >
              {isRegister
                ? (t.auth?.hasAccount || "Already have an account? Sign in")
                : (t.auth?.noAccount || "Don't have an account? Register")}
            </button>
          ) : (
            !isRegister && (
              <p className="text-xs text-muted/60">
                {registrationMode === "invite"
                  ? "请联系管理员获取账号"
                  : "注册已关闭"}
              </p>
            )
          )}
        </div>
      </div>
    </div>
  );
}
