"use client";

import { useEffect, useState } from "react";

const endpoints: Record<string, string> = {
  start: "flows",
  identify: "flows/identify",
  password: "flows/method",
  cancel: "flows/current",
  authenticate: "flows/password",
  register: "flows/register",
  otp: "flows/method",
  verify: "challenges/verify",
  resend: "challenges/resend",
  recover: "recovery",
  reset: "recovery/reset",
};

const failures: Record<number, string> = {
  400: "We couldn’t read the request. Please start again.",
  401: "We couldn’t verify your details. Check them and try again.",
  403: "This request isn’t allowed. Please start again.",
  409: "Your sign-in step changed. Reload this page to continue.",
  410: "Your sign-in expired. Please start again.",
  422: "Check your entries and try again.",
  429: "Please wait before trying again.",
  500: "Something went wrong. Please try again later.",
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
  const [resuming, setResuming] = useState(true);

  useEffect(() => {
    const controller = new AbortController();
    async function resume() {
      try {
        const response = await fetch("/api/v1/auth/flows/current", {
          cache: "no-store",
          signal: controller.signal,
        });
        if (response.status === 204) return;
        if (!response.ok) {
          if (!controller.signal.aborted)
            setError(failures[response.status] ?? "Couldn’t resume sign-in.");
          return;
        }
        const current: Flow = await response.json();
        if (!controller.signal.aborted) setFlow(current);
      } catch {
        if (!controller.signal.aborted)
          setError("Couldn’t resume sign-in. Please start again.");
      } finally {
        if (!controller.signal.aborted) setResuming(false);
      }
    }
    void resume();
    return () => controller.abort();
  }, []);

  async function send(action: string, fields: Record<string, unknown> = {}) {
    setBusy(true);
    setError("");
    try {
      const res = await fetch(`/api/v1/auth/${endpoints[action]}`, {
        method: action === "cancel" ? "DELETE" : "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          version: flow?.version,
          method:
            action === "otp"
              ? "email_otp"
              : action === "password"
                ? "password"
                : undefined,
          ...fields,
        }),
      });
      if (!res.ok) {
        if (res.status === 410) {
          setFlow(undefined);
          setEditing(false);
        }
        setError(
          failures[res.status] ?? "We couldn’t continue. Please try again.",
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
  if (resuming)
    return (
      <main className="m-auto" role="status">
        Loading sign-in…
      </main>
    );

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
            <button
              type="button"
              className="underline"
              onClick={() => send("start")}
            >
              Start again
            </button>
          )}
        </fieldset>
      </form>
    </main>
  );
}
