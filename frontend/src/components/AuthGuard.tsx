"use client";

import React, { useEffect, useState } from "react";
import LanguageSwitcher from "@/components/LanguageSwitcher";
import SiteLogo from "@/components/SiteLogo";
import { useAuth } from "@/lib/auth-context";
import { useTranslation } from "@/lib/i18n";
import { useTheme } from "@/lib/theme-context";
import { useSiteSettings } from "@/hooks/useSiteSettings";
import {
  User,
  Lock,
  Eye,
  EyeOff,
  LogIn,
  UserPlus,
  Sparkles,
  BookOpen,
  Bookmark,
  Library,
  Sun,
  Moon,
  Loader2,
  AlertCircle,
  Smile,
} from "lucide-react";
import "./auth-playful.css";

type ActiveField = "none" | "username" | "nickname" | "password";

export function AuthGuard({ children }: { children: React.ReactNode }) {
  const { user, loading, needsSetup } = useAuth();
  const { siteIcon, iconVersion } = useSiteSettings();
  const t = useTranslation();

  if (loading) {
    return (
      <div className="auth-stage">
        <div className="auth-orb auth-orb-1" aria-hidden="true" />
        <div className="auth-orb auth-orb-2" aria-hidden="true" />
        <div className="flex flex-col items-center gap-4">
          <div className="auth-logo-btn pointer-events-none">
            <div className="auth-logo-inner">
              <SiteLogo siteIcon={siteIcon} iconVersion={iconVersion} className="h-full w-full" />
            </div>
          </div>
          <div className="flex items-center gap-2 text-sm font-medium text-muted">
            <Loader2 aria-hidden="true" className="h-4 w-4 animate-spin text-accent" />
            <span>{t.common.loading}</span>
          </div>
        </div>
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

interface AuthHeaderProps {
  title: string;
  description?: string;
  activeField: ActiveField;
  showPassword: boolean;
  isRegister?: boolean;
  isSetup?: boolean;
  submitting: boolean;
  hasError: boolean;
}

function AuthTopBar() {
  const t = useTranslation();
  const { theme, toggleTheme } = useTheme();

  return (
    <div className="auth-topbar">
      <button
        type="button"
        onClick={toggleTheme}
        className="auth-theme-btn focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
        aria-label={theme === "dark" ? (t.readerToolbar?.dayMode || "日间模式") : (t.readerToolbar?.nightMode || "夜间模式")}
        title={theme === "dark" ? (t.readerToolbar?.dayMode || "日间模式") : (t.readerToolbar?.nightMode || "夜间模式")}
      >
        {theme === "dark" ? <Sun aria-hidden="true" className="h-4 w-4" /> : <Moon aria-hidden="true" className="h-4 w-4" />}
      </button>
      <LanguageSwitcher />
    </div>
  );
}

function AuthHeader({
  title,
  description,
  activeField,
  showPassword,
  isRegister = false,
  isSetup = false,
  submitting,
  hasError,
}: AuthHeaderProps) {
  const t = useTranslation();
  const { siteName, siteIcon, iconVersion } = useSiteSettings();
  const [boopCount, setBoopCount] = useState(0);
  const [booping, setBooping] = useState(false);

  const displayName = siteName === "NowenReader" ? t.auth.defaultSiteName : siteName;

  useEffect(() => {
    document.title = `${title} · ${displayName}`;
  }, [title, displayName]);

  useEffect(() => {
    if (activeField !== "none") {
      setBoopCount(0);
    }
  }, [activeField]);

  const handleLogoBoop = () => {
    setBoopCount((count) => (count % 3) + 1);
    setBooping(false);
    requestAnimationFrame(() => setBooping(true));
  };

  let moodText = t.auth.moodIdle;
  let moodDotClass = "text-blue-400";
  let moodPillExtra = "";

  if (submitting) {
    moodText = t.auth.moodSubmitting;
    moodDotClass = "text-indigo-400";
  } else if (hasError) {
    moodText = t.auth.moodError;
    moodDotClass = "text-red-400";
    moodPillExtra = "is-error";
  } else if (boopCount > 0) {
    const boopTexts = [t.auth.moodBoop1, t.auth.moodBoop2, t.auth.moodBoop3];
    moodText = boopTexts[(boopCount - 1) % boopTexts.length];
    moodDotClass = "text-cyan-400";
  } else if (activeField === "password") {
    if (showPassword) {
      moodText = t.auth.moodPasswordVisible;
      moodDotClass = "text-amber-400";
      moodPillExtra = "is-peeking";
    } else {
      moodText = t.auth.moodPasswordHidden;
      moodDotClass = "text-violet-400";
    }
  } else if (activeField === "username" || activeField === "nickname") {
    moodText = t.auth.moodUsername;
    moodDotClass = "text-emerald-400";
  } else if (isSetup) {
    moodText = t.auth.moodSetup;
    moodDotClass = "text-blue-400";
  } else if (isRegister) {
    moodText = t.auth.moodRegister;
    moodDotClass = "text-cyan-400";
  }

  const logoStateClass = [
    booping ? "is-booping" : "",
    activeField === "password" ? (showPassword ? "is-peeking" : "is-secret") : "",
  ]
    .filter(Boolean)
    .join(" ");

  return (
    <div className="mb-7 text-center">
        <div className="mb-4 flex justify-center">
          <div key={moodText} className={`auth-mood-pill ${moodPillExtra}`.trim()}>
            <span className={`auth-breathing-dot ${moodDotClass}`} aria-hidden="true" />
            <span>{moodText}</span>
          </div>
        </div>

        <div className="mb-4 flex justify-center">
          <button
            type="button"
            onClick={handleLogoBoop}
            onAnimationEnd={() => setBooping(false)}
            title={t.auth.logoBoopHint}
            aria-label={`${displayName} Logo`}
            className={`auth-logo-btn focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-accent ${logoStateClass}`.trim()}
          >
            <span className="auth-logo-inner">
              <SiteLogo
                siteIcon={siteIcon}
                iconVersion={iconVersion}
                alt=""
                className="h-full w-full"
              />
            </span>
            <span className="auth-logo-badge" aria-hidden="true">
              {activeField === "password" && !showPassword ? (
                <Lock className="h-3.5 w-3.5" />
              ) : (
                <Sparkles className="h-3.5 w-3.5" />
              )}
            </span>
          </button>
        </div>

        <h1 className="text-balance text-3xl font-extrabold tracking-tight text-foreground">
          {displayName}
        </h1>
        <p className="mt-1.5 text-sm font-semibold text-accent">{title}</p>
        {description && (
          <p className="mt-1 text-pretty text-xs sm:text-sm text-muted">
            {description}
          </p>
        )}
    </div>
  );
}

function AuthBackdrop() {
  return (
    <>
      <div className="auth-orb auth-orb-1" aria-hidden="true" />
      <div className="auth-orb auth-orb-2" aria-hidden="true" />
      <div className="auth-orb auth-orb-3" aria-hidden="true" />

      <div className="auth-charm auth-charm-1" aria-hidden="true">
        <BookOpen className="h-5 w-5" />
      </div>
      <div className="auth-charm auth-charm-2" aria-hidden="true">
        <Sparkles className="h-5 w-5" />
      </div>
      <div className="auth-charm auth-charm-3" aria-hidden="true">
        <Bookmark className="h-5 w-5" />
      </div>
      <div className="auth-charm auth-charm-4" aria-hidden="true">
        <Library className="h-5 w-5" />
      </div>
    </>
  );
}

function SetupPage() {
  const { register } = useAuth();
  const t = useTranslation();
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [nickname, setNickname] = useState("");
  const [showPassword, setShowPassword] = useState(false);
  const [activeField, setActiveField] = useState<ActiveField>("none");
  const [error, setError] = useState("");
  const [shaking, setShaking] = useState(false);
  const [submitting, setSubmitting] = useState(false);

  const triggerShake = () => {
    setShaking(false);
    requestAnimationFrame(() => setShaking(true));
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError("");
    setSubmitting(true);
    try {
      await register(username, password, nickname || undefined);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Registration failed");
      triggerShake();
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="auth-stage">
      <AuthBackdrop />
      <AuthTopBar />
      <div className="relative z-10 w-full max-w-md">
        <AuthHeader
          title={t.auth.setupTitle}
          description={t.auth.setupDesc}
          activeField={activeField}
          showPassword={showPassword}
          isSetup
          submitting={submitting}
          hasError={Boolean(error)}
        />

        <div
          className={`auth-glass-card ${shaking ? "is-shaking" : ""}`.trim()}
          onAnimationEnd={() => setShaking(false)}
        >
          <form onSubmit={handleSubmit} className="space-y-4">
            <div className="auth-field">
              <label htmlFor="setup-username" className="sr-only">
                {t.auth?.username || "Username"}
              </label>
              <span className="auth-field-icon" aria-hidden="true">
                <User className="h-4 w-4" />
              </span>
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
                onFocus={() => setActiveField("username")}
                onBlur={() => setActiveField("none")}
                onChange={(e) => setUsername(e.target.value)}
                placeholder={t.auth?.username || "Username"}
                className="auth-input"
                required
                minLength={3}
                maxLength={32}
              />
            </div>

            <div className="auth-field">
              <label htmlFor="setup-nickname" className="sr-only">
                {t.auth?.nickname || "Nickname (optional)"}
              </label>
              <span className="auth-field-icon" aria-hidden="true">
                <Smile className="h-4 w-4" />
              </span>
              <input
                id="setup-nickname"
                name="nickname"
                type="text"
                autoComplete="nickname"
                enterKeyHint="next"
                value={nickname}
                onFocus={() => setActiveField("nickname")}
                onBlur={() => setActiveField("none")}
                onChange={(e) => setNickname(e.target.value)}
                placeholder={t.auth?.nickname || "Nickname (optional)"}
                className="auth-input"
              />
            </div>

            <div className="auth-field">
              <label htmlFor="setup-password" className="sr-only">
                {t.auth?.password || "Password"}
              </label>
              <span className="auth-field-icon" aria-hidden="true">
                <Lock className="h-4 w-4" />
              </span>
              <input
                id="setup-password"
                name="password"
                type={showPassword ? "text" : "password"}
                autoComplete="new-password"
                enterKeyHint="done"
                value={password}
                onFocus={() => setActiveField("password")}
                onBlur={() => setActiveField("none")}
                onChange={(e) => setPassword(e.target.value)}
                placeholder={t.auth?.password || "Password"}
                className="auth-input"
                required
                minLength={6}
              />
              <button
                type="button"
                onClick={() => setShowPassword(!showPassword)}
                aria-label={showPassword ? (t.auth?.hidePassword || "Hide password") : (t.auth?.showPassword || "Show password")}
                aria-pressed={showPassword}
                className="auth-eye-btn focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
              >
                {showPassword ? <EyeOff aria-hidden="true" className="h-4 w-4" /> : <Eye aria-hidden="true" className="h-4 w-4" />}
              </button>
            </div>

            {error && (
              <div
                role="alert"
                className="flex items-center justify-center gap-2 rounded-xl border border-red-500/25 bg-red-500/10 px-3.5 py-2.5 text-sm text-red-400"
              >
                <AlertCircle aria-hidden="true" className="h-4 w-4 shrink-0" />
                <span>{error}</span>
              </div>
            )}

            <button
              type="submit"
              disabled={submitting}
              className="auth-submit-btn focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
            >
              {submitting ? (
                <Loader2 aria-hidden="true" className="h-4 w-4 animate-spin" />
              ) : (
                <UserPlus aria-hidden="true" className="h-4 w-4" />
              )}
              {submitting ? t.common.loading : (t.auth?.createAccount || "Create Account")}
            </button>
          </form>
        </div>
      </div>
    </div>
  );
}

function LoginPage() {
  const { login, register, registrationMode } = useAuth();
  const t = useTranslation();
  const canRegister = registrationMode === "open";
  const [isRegister, setIsRegister] = useState(false);
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [nickname, setNickname] = useState("");
  const [showPassword, setShowPassword] = useState(false);
  const [activeField, setActiveField] = useState<ActiveField>("none");
  const [error, setError] = useState("");
  const [shaking, setShaking] = useState(false);
  const [submitting, setSubmitting] = useState(false);

  const triggerShake = () => {
    setShaking(false);
    requestAnimationFrame(() => setShaking(true));
  };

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
      triggerShake();
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="auth-stage">
      <AuthBackdrop />
      <AuthTopBar />
      <div className="relative z-10 w-full max-w-md">
        <AuthHeader
          title={isRegister ? t.auth.registerTitle : t.auth.loginTitle}
          description={isRegister ? t.auth.registerSubtitle : t.auth.loginSubtitle}
          activeField={activeField}
          showPassword={showPassword}
          isRegister={isRegister}
          submitting={submitting}
          hasError={Boolean(error)}
        />

        <div
          className={`auth-glass-card ${shaking ? "is-shaking" : ""}`.trim()}
          onAnimationEnd={() => setShaking(false)}
        >
          {canRegister && (
            <div className="auth-mode-switch" role="tablist" aria-label={t.auth.loginTitle}>
              <div className={`auth-mode-thumb ${isRegister ? "is-register" : ""}`.trim()} aria-hidden="true" />
              <button
                type="button"
                role="tab"
                aria-selected={!isRegister}
                onClick={() => {
                  setIsRegister(false);
                  setError("");
                }}
                className={`auth-mode-tab focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent ${!isRegister ? "is-active" : ""}`.trim()}
              >
                <LogIn aria-hidden="true" className="h-4 w-4" />
                <span>{t.auth?.login || "Login"}</span>
              </button>
              <button
                type="button"
                role="tab"
                aria-selected={isRegister}
                onClick={() => {
                  setIsRegister(true);
                  setError("");
                }}
                className={`auth-mode-tab focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent ${isRegister ? "is-active" : ""}`.trim()}
              >
                <UserPlus aria-hidden="true" className="h-4 w-4" />
                <span>{t.auth?.register || "Register"}</span>
              </button>
            </div>
          )}

          {import.meta.env.MODE === "showcase" && (
            <button
              type="button"
              disabled={submitting}
              onClick={async () => {
                setSubmitting(true);
                setError("");
                try {
                  await login("demo", "");
                } catch {
                  setError("演示账号暂时无法登录，请重试。");
                  triggerShake();
                } finally {
                  setSubmitting(false);
                }
              }}
              className="auth-submit-btn mb-4 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
            >
              <Sparkles aria-hidden="true" className="h-4 w-4" />
              以 demo 身份登录
            </button>
          )}

          <form onSubmit={handleSubmit} className="space-y-4">
            <div className="auth-field">
              <label htmlFor="auth-username" className="sr-only">
                {t.auth?.username || "Username"}
              </label>
              <span className="auth-field-icon" aria-hidden="true">
                <User className="h-4 w-4" />
              </span>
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
                onFocus={() => setActiveField("username")}
                onBlur={() => setActiveField("none")}
                onChange={(e) => setUsername(e.target.value)}
                placeholder={t.auth?.username || "Username"}
                className="auth-input"
                required
                minLength={3}
              />
            </div>

            {isRegister && (
              <div className="auth-field">
                <label htmlFor="auth-nickname" className="sr-only">
                  {t.auth?.nickname || "Nickname"}
                </label>
                <span className="auth-field-icon" aria-hidden="true">
                  <Smile className="h-4 w-4" />
                </span>
                <input
                  id="auth-nickname"
                  name="nickname"
                  type="text"
                  autoComplete="nickname"
                  enterKeyHint="next"
                  value={nickname}
                  onFocus={() => setActiveField("nickname")}
                  onBlur={() => setActiveField("none")}
                  onChange={(e) => setNickname(e.target.value)}
                  placeholder={t.auth?.nickname || "Nickname"}
                  className="auth-input"
                />
              </div>
            )}

            <div className="auth-field">
              <label htmlFor="auth-password" className="sr-only">
                {t.auth?.password || "Password"}
              </label>
              <span className="auth-field-icon" aria-hidden="true">
                <Lock className="h-4 w-4" />
              </span>
              <input
                id="auth-password"
                name="password"
                type={showPassword ? "text" : "password"}
                autoComplete={isRegister ? "new-password" : "current-password"}
                enterKeyHint="done"
                value={password}
                onFocus={() => setActiveField("password")}
                onBlur={() => setActiveField("none")}
                onChange={(e) => setPassword(e.target.value)}
                placeholder={t.auth?.password || "Password"}
                className="auth-input"
                required
                minLength={6}
              />
              <button
                type="button"
                onClick={() => setShowPassword(!showPassword)}
                aria-label={showPassword ? (t.auth?.hidePassword || "Hide password") : (t.auth?.showPassword || "Show password")}
                aria-pressed={showPassword}
                className="auth-eye-btn focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
              >
                {showPassword ? <EyeOff aria-hidden="true" className="h-4 w-4" /> : <Eye aria-hidden="true" className="h-4 w-4" />}
              </button>
            </div>

            {error && (
              <div
                role="alert"
                className="flex items-center justify-center gap-2 rounded-xl border border-red-500/25 bg-red-500/10 px-3.5 py-2.5 text-sm text-red-400"
              >
                <AlertCircle aria-hidden="true" className="h-4 w-4 shrink-0" />
                <span>{error}</span>
              </div>
            )}

            <button
              type="submit"
              disabled={submitting}
              className="auth-submit-btn focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
            >
              {submitting ? (
                <Loader2 aria-hidden="true" className="h-4 w-4 animate-spin" />
              ) : isRegister ? (
                <UserPlus aria-hidden="true" className="h-4 w-4" />
              ) : (
                <LogIn aria-hidden="true" className="h-4 w-4" />
              )}
              {submitting
                ? t.common.loading
                : isRegister
                  ? (t.auth?.register || "Register")
                  : (t.auth?.login || "Login")}
            </button>
          </form>
        </div>

        <div className="mt-5 text-center">
          {canRegister ? (
            <button
              type="button"
              onClick={() => {
                setIsRegister(!isRegister);
                setError("");
              }}
              className="text-sm font-medium text-accent hover:underline"
            >
              {isRegister
                ? (t.auth?.hasAccount || "Already have an account? Sign in")
                : (t.auth?.noAccount || "Don't have an account? Register")}
            </button>
          ) : (
            !isRegister && (
              <p className="text-xs text-muted/75">
                {registrationMode === "invite"
                  ? t.auth.registrationInviteOnly
                  : t.auth.registrationClosed}
              </p>
            )
          )}
        </div>

        {!isRegister && (
          <div className="mt-2.5 text-center">
            <a
              href="https://github.com/cropflre/nowen-reader/blob/main/docs/FAQ.md#管理员忘记密码怎么办"
              target="_blank"
              rel="noopener noreferrer"
              className="rounded-sm text-xs sm:text-sm text-muted hover:text-accent hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
            >
              {t.auth.adminPasswordRecovery}
            </a>
          </div>
        )}
      </div>
    </div>
  );
}
