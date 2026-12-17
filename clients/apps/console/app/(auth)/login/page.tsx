"use client";

import { useState } from "react";

const endpoints: Record<string, string> = {
  start: "flows",
  identify: "flows/identify",
  password: "flows/password",
  cancel: "flows/cancel",
  authenticate: "password",
  register: "register",
  otp: "challenges",
  verify: "challenges/verify",
  resend: "challenges/resend",
  recover: "recovery",
  reset: "recovery/reset",
};

type Flow = {
  state: string;
  version: number;
  email?: string;
  exchange?: string;
};
const titles: Record<string, string> = {
  identify: "Sign in or create an account",
  method: "How would you like to continue?",
  password: "Enter your password",
  email_verification: "Check your email",
  registration: "Create your account",
  recovery: "Choose a new password",
  cancelled: "Sign-in cancelled",
};

export default function LoginPage() {
  const [flow, setFlow] = useState<Flow>();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [editing, setEditing] = useState(false);
  async function send(action: string, fields: Record<string, unknown> = {}) {
    setBusy(true);
    setError("");
    try {
      const res = await fetch(`/api/v1/auth/${endpoints[action]}`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ version: flow?.version, ...fields }),
      });
      if (!res.ok) {
        setError(
          res.status === 429
            ? "Please wait before trying again."
            : res.status === 503
              ? "Email delivery failed. Start again."
              : "We couldn’t continue. Check your details or start again.",
        );
        return;
      }
      const next: Flow = await res.json();
      if (next.state === "completed") {
        window.location.replace(
          next.exchange ? `/verify#${encodeURIComponent(next.exchange)}` : "/",
        );
        return;
      }
      setEditing(false);
      setFlow(next);
    } catch {
      setError("Couldn’t reach Kegryn. Try again.");
    } finally {
      setBusy(false);
    }
  }
  // Start on submission to avoid creating competing cookies during hydration.
  const state = editing ? "identify" : (flow?.state ?? "identify");
  const button = (label: string, action: string) => (
    <button
      type="button"
      className="w-full rounded-full border px-4 py-3 hover:bg-neutral-100"
      onClick={() => send(action)}
    >
      {label}
    </button>
  );
  return (
    <main className="m-auto w-full max-w-sm px-6 py-12 text-center">
      <p className="mb-8 font-semibold">Kegryn</p>
      <h1 className="mb-6 text-3xl font-semibold tracking-tight">
        {titles[state]}
      </h1>
      <form
        key={flow?.version}
        onSubmit={async (event) => {
          event.preventDefault();
          const fields = Object.fromEntries(new FormData(event.currentTarget));
          if (state === "identify" && !flow) {
            await send("start", fields);
            return;
          }
          const action = (
            {
              identify: "identify",
              password: "authenticate",
              registration: "register",
              email_verification: "verify",
              recovery: "reset",
            } as Record<string, string>
          )[state];
          if (action) await send(action, fields);
        }}
      >
        <fieldset
          disabled={busy}
          className="flex flex-col gap-4 disabled:opacity-60"
        >
          {flow?.email && !editing && (
            <p className="break-words">
              {flow.email}{" "}
              <button
                type="button"
                className="underline"
                onClick={() => setEditing(true)}
              >
                Edit
              </button>
            </p>
          )}
          {state === "identify" && (
            <input
              className="rounded-xl border p-4"
              type="email"
              autoComplete="email"
              name="email"
              aria-label="Email address"
              placeholder="Email address"
              defaultValue={flow?.email}
              required
            />
          )}
          {state === "method" && button("Continue with password", "password")}
          {state === "registration" && (
            <input
              className="rounded-xl border p-4"
              name="name"
              aria-label="Name"
              placeholder="Name"
              autoComplete="name"
              maxLength={100}
            />
          )}
          {["password", "registration", "recovery"].includes(state) && (
            <>
              <input
                className="rounded-xl border p-4"
                type="password"
                name="password"
                aria-label="Password"
                placeholder={
                  state === "registration" ? "Password (optional)" : "Password"
                }
                required={state !== "registration"}
                minLength={state === "password" ? 1 : 12}
                autoComplete={
                  state === "password" ? "current-password" : "new-password"
                }
              />
              {state !== "password" && (
                <small>Use at least 12 characters.</small>
              )}
            </>
          )}
          {state === "email_verification" && (
            <>
              <p>Enter the six-digit code we sent you.</p>
              <input
                className="rounded-xl border p-4 text-center tracking-widest"
                aria-label="Verification code"
                name="code"
                autoComplete="one-time-code"
                inputMode="numeric"
                pattern="[0-9]{6}"
                required
              />
            </>
          )}
          {!["method", "cancelled"].includes(state) && (
            <button
              className="rounded-full bg-black px-4 py-3 text-white"
              type="submit"
            >
              Continue
            </button>
          )}
          {["method", "password"].includes(state) &&
            button("Email me a code", "otp")}
          {state === "password" && button("Forgot password?", "recover")}
          {state === "email_verification" && (
            <>
              {button("Resend code", "resend")}
              {button("Use password", "password")}
            </>
          )}
          {error && <p role="alert">{error}</p>}
          {flow && state !== "cancelled" && (
            <button type="button" onClick={() => send("cancel")}>
              Cancel
            </button>
          )}
          {(error || state === "cancelled") && (
            <a href="/login" className="underline">
              Start again
            </a>
          )}
        </fieldset>
      </form>
    </main>
  );
}
