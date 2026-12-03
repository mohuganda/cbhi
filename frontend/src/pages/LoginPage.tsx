import { FormEvent, useState } from "react";
import { Button, Checkbox, InlineNotification, Link, PasswordInput, TextInput } from "@carbon/react";
import { ArrowRight, HealthCross, Help, Login, Security, UserMultiple } from "@carbon/icons-react";
import { login } from "../api/auth";
import type { AuthUser } from "../api/auth";
import cbhiIllustration from "../assets/cbhi_illustration.png";
import ministryLogo from "../assets/logo.png";

type LoginPageProps = {
  onLogin: (user: AuthUser) => void;
};

export function LoginPage({ onLogin }: LoginPageProps) {
  const [identifier, setIdentifier] = useState("");
  const [password, setPassword] = useState("");
  const [rememberMe, setRememberMe] = useState(true);
  const [error, setError] = useState("");
  const [submitting, setSubmitting] = useState(false);

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError("");
    setSubmitting(true);

    try {
      const result = await login(identifier, password);
      const storage = rememberMe ? localStorage : sessionStorage;
      storage.setItem("cbhi_access_token", result.access_token);
      storage.setItem("cbhi_token_expires_at", String(Date.now() + result.expires_in * 1000));
      storage.setItem("cbhi_user", JSON.stringify(result.user));
      onLogin(result.user);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Unable to sign in. Please try again.");
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <main className="login-page">
      <section className="login-intro" aria-label="Community Based Health Financing">
        <div className="login-brand">
          <img className="login-brand-logo" src={ministryLogo} alt="Ministry of Health Uganda" />
          <div>
            <strong>CBHF</strong>
            <span>Community Based Health Financing</span>
          </div>
        </div>

        <div className="intro-copy">
          <p className="intro-kicker">COMMUNITY POWERED HEALTHCARE</p>
          <h1>Health services<br />closer to you.</h1>
          <p>
            A secure platform for community health financing and better access to care.
          </p>
          <ul className="login-benefits" aria-label="Platform benefits">
            <li><span><Security size={18} /></span>Secure &amp; reliable</li>
            <li><span><UserMultiple size={18} /></span>Member focused</li>
            <li><span><HealthCross size={18} /></span>Better health outcomes</li>
          </ul>
        </div>
        <img className="login-illustration" src={cbhiIllustration} alt="A family walking toward a community health centre" />
      </section>

      <section className="login-panel">
        <div className="login-card">
          <div className="mobile-brand">
            <img className="login-brand-logo" src={ministryLogo} alt="Ministry of Health Uganda" />
            <div>
              <strong>CBHF</strong>
              <span>Community Based Health Financing</span>
            </div>
          </div>
          <p className="login-eyebrow">Welcome back</p>
          <h2>Sign in to your account</h2>
          <p className="login-subtitle">Enter your details to continue to the CBHF portal.</p>

          {error && (
            <InlineNotification
              className="login-notification"
              kind="error"
              lowContrast
              title="Unable to sign in"
              subtitle={error}
              onClose={() => setError("")}
            />
          )}

          <form className="login-form" onSubmit={handleSubmit}>
            <TextInput
              id="identifier"
              autoComplete="username"
              autoFocus
              labelText="Username"
              name="identifier"
              placeholder="Enter your username"
              required
              size="lg"
              value={identifier}
              onChange={(event) => setIdentifier(event.target.value)}
            />

            <PasswordInput
              id="password"
              autoComplete="current-password"
              hidePasswordLabel="Hide password"
              labelText="Password"
              name="password"
              onChange={(event) => setPassword(event.target.value)}
              placeholder="Enter your password"
              required
              showPasswordLabel="Show password"
              size="lg"
              value={password}
            />

            <div className="login-options">
              <Checkbox id="remember-me" labelText="Remember me" checked={rememberMe} onChange={(_, data) => setRememberMe(data.checked)} />
              <Link href="mailto:support@health.go.ug">Forgot password?</Link>
            </div>

            <Button className="login-submit" type="submit" disabled={submitting} renderIcon={ArrowRight} size="lg">
              {submitting ? "Signing in…" : "Sign in"}
            </Button>
          </form>

          <div className="login-help"><Help size={16} /><span>Need help? <Link href="mailto:support@health.go.ug">Contact system support</Link></span></div>
        </div>

        <footer className="login-footer">© 2026 Ministry of Health, Uganda <span>•</span> CBHF Management System</footer>
      </section>
    </main>
  );
}
