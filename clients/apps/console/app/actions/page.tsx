"use client";

import { useEffect, useState } from "react";

type Named = { id: string; name: string };
type Review = {
  invocation_id: string;
  name: string;
  agent_id: string;
  call_id: string;
  expires_at: string;
};
type Event = {
  sequence: number;
  name: string;
  decision: string;
  invocation_id: string;
  occurred_at: string;
  actor_id?: string;
};
type Action = {
  name: string;
  region: string;
  mode: string;
  description: string;
};
const control =
  "rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm disabled:opacity-50";
const button = `${control} hover:bg-slate-100 cursor-pointer`;
const primary =
  "rounded-lg bg-teal-800 px-4 py-2 text-sm font-semibold text-white hover:bg-teal-900 disabled:opacity-50 cursor-pointer";
const card = "rounded-2xl border border-slate-200 bg-white p-5 shadow-sm";
const title = "text-lg font-semibold tracking-tight";
const uuid = /^[\da-f]{8}-(?:[\da-f]{4}-){3}[\da-f]{12}$/i;

async function request(org: string, path: string, init: RequestInit = {}) {
  const response = await fetch(`/api/v1/${path}`, {
    ...init,
    cache: "no-store",
    headers: { "X-Organization-ID": org, "Content-Type": "application/json" },
  });
  if (!response.ok)
    throw new Error(
      (await response.json().catch(() => null))?.error?.message ??
        "Request failed. Refresh and try again.",
    );
  return response;
}

async function read<T>(org: string, path: string): Promise<T> {
  return (await (await request(org, path)).json()).data;
}

function useList<T>(org: string, path: string, poll = false) {
  const [items, setItems] = useState<T[]>([]);
  const [error, setError] = useState("");
  const [version, setVersion] = useState(0);
  // biome-ignore lint/correctness/useExhaustiveDependencies: version triggers a fresh read after mutation.
  useEffect(() => {
    let active = true;
    let timer: number;
    async function load() {
      try {
        const data = await read<T[]>(org, path);
        if (active) {
          setItems(data ?? []);
          setError("");
        }
      } catch (e) {
        if (active) {
          setError((e as Error).message);
          setItems([]);
        }
      }
      if (active && poll) timer = window.setTimeout(load, 3000);
    }
    void load();
    return () => {
      active = false;
      clearTimeout(timer);
    };
  }, [org, path, poll, version]);
  return { items, error, refresh: () => setVersion((v) => v + 1) };
}

function Policies({
  org,
  agent,
  admin,
}: {
  org: string;
  agent: string;
  admin: boolean;
}) {
  const path = `agents/${agent}/actions`;
  const actions = useList<Action>(org, path);
  const [session, setSession] = useState("");
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState(false);
  async function apply(name: string, mode?: string) {
    setBusy(true);
    try {
      if (mode) {
        await request(org, `${path}/${name}`, {
          method: "PUT",
          body: JSON.stringify({ mode }),
        });
        actions.refresh();
        setMessage(`${name} updated. New permissions apply to new sessions.`);
      } else {
        const result = await read<{ decision: string }>(
          org,
          `sessions/${session}/actions/${name}/simulate`,
        );
        setMessage(`${name} · ${session} · ${result.decision}`);
      }
    } catch (e) {
      setMessage((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  return (
    <div className="mt-4 space-y-3">
      <label className="block text-sm">
        Live session ID for simulation
        <input
          className={`${control} mt-1 w-full`}
          placeholder="Session UUID"
          value={session}
          onChange={(e) => setSession(e.target.value.trim())}
        />
      </label>
      {actions.items.map((a) => (
        <form
          key={a.name + a.mode}
          className="border-t border-slate-200 py-3"
          onSubmit={(e) => {
            e.preventDefault();
            void apply(
              a.name,
              String(new FormData(e.currentTarget).get("mode")),
            );
          }}
        >
          <strong>{a.name}</strong> · {a.region}
          <p className="my-2 text-sm text-slate-600">{a.description}</p>
          <div className="flex flex-wrap gap-2">
            <select
              name="mode"
              aria-label={`${a.name} permission`}
              defaultValue={a.mode}
              className={control}
              disabled={!admin || busy}
            >
              <option value="disabled">Disabled</option>
              <option value="approval">Require approval</option>
              <option value="automatic">Automatic</option>
            </select>
            {admin && (
              <button type="submit" className={primary} disabled={busy}>
                Save
              </button>
            )}
            <button
              className={button}
              type="button"
              disabled={busy || !uuid.test(session)}
              onClick={() => apply(a.name)}
            >
              Simulate
            </button>
          </div>
        </form>
      ))}
      <p role="status" className="text-sm">
        {actions.error ||
          message ||
          (!actions.items.length && "No regional actions registered.")}
      </p>
    </div>
  );
}

function Workspace({ org, admin }: { org: string; admin: boolean }) {
  const queue = useList<Review>(org, "actions/approvals", true);
  const agents = useList<Named>(org, "agents");
  const [agent, setAgent] = useState("");
  const [call, setCall] = useState("");
  const [events, setEvents] = useState<Event[]>([]);
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);
  async function run(task: () => Promise<void>) {
    setBusy(true);
    setNotice("");
    try {
      await task();
    } catch (e) {
      setNotice((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  function decide(item: Review, approved: boolean) {
    void run(async () => {
      await request(org, `actions/approvals/${item.invocation_id}`, {
        method: "POST",
        body: JSON.stringify({ approved }),
      });
      queue.refresh();
      setCall(item.call_id);
      setEvents([]);
      setNotice(
        item.name +
          (approved
            ? " approved. Check the receipt for execution status."
            : " rejected."),
      );
    });
  }
  function inspect(view: string) {
    void run(async () => {
      setEvents([]);
      const data = await read<Event[]>(org, `calls/${call}/actions/${view}`);
      setEvents(data ?? []);
      if (!data?.length) setNotice("No recorded actions for this call.");
      if (data?.length === 1000)
        setNotice(
          "Showing the first 1,000 records. Use the audit export for more.",
        );
    });
  }
  async function download() {
    const pages: BlobPart[] = [];
    let cursor = 0;
    for (;;) {
      const text = await (
        await request(org, `actions/audit.ndjson?after=${cursor}`)
      ).text();
      if (!text.trim()) break;
      pages.push(text);
      const lines = text.trim().split("\n");
      if (lines.length < 1000) break;
      cursor = JSON.parse(lines[lines.length - 1]).sequence;
    }
    const link = document.createElement("a");
    link.href = URL.createObjectURL(
      new Blob(pages, { type: "application/x-ndjson" }),
    );
    link.download = `actions-${org}.ndjson`;
    link.click();
    setTimeout(() => URL.revokeObjectURL(link.href), 1000);
  }
  return (
    <div className="grid gap-5 lg:grid-cols-[1.3fr_1fr]">
      <div className="space-y-5">
        <section className={card}>
          <div className="flex items-center justify-between">
            <h2 className={title}>Awaiting approval</h2>
            <span className="rounded-full bg-teal-50 px-3 py-1 text-xs text-teal-900">
              Every 3 seconds
            </span>
          </div>
          <p className="py-3 text-sm text-slate-600">
            {queue.error ||
              (!queue.items.length
                ? "No pending requests."
                : "Review each request before it expires.")}
          </p>
          {queue.items.map((item) => (
            <article
              className="space-y-2 border-t border-slate-200 py-3"
              key={item.invocation_id}
            >
              <strong>{item.name}</strong> · expires{" "}
              {new Date(item.expires_at).toLocaleTimeString()}
              <p className="text-sm">
                Agent{" "}
                {agents.items.find((a) => a.id === item.agent_id)?.name ??
                  item.agent_id}
              </p>
              <p className="break-all font-mono text-xs">Call {item.call_id}</p>
              {admin && (
                <div className="flex gap-2">
                  <button
                    type="button"
                    disabled={busy}
                    className={primary}
                    onClick={() => decide(item, true)}
                  >
                    Approve once
                  </button>
                  <button
                    type="button"
                    disabled={busy}
                    className={button}
                    onClick={() => decide(item, false)}
                  >
                    Reject
                  </button>
                </div>
              )}
            </article>
          ))}
        </section>
        <section className={card}>
          <h2 className={title}>Call history</h2>
          <input
            aria-label="Call ID"
            className={`${control} my-3 w-full`}
            placeholder="Call UUID"
            disabled={busy}
            value={call}
            onChange={(e) => {
              setCall(e.target.value.trim());
              setEvents([]);
            }}
          />
          <div className="flex flex-wrap gap-2">
            {["timeline", "receipts"].map((v) => (
              <button
                className={`${button} capitalize`}
                key={v}
                type="button"
                disabled={busy || !uuid.test(call)}
                onClick={() => inspect(v)}
              >
                {v}
              </button>
            ))}
            <button
              type="button"
              className={button}
              disabled={busy}
              onClick={() => run(download)}
            >
              Export organization audit
            </button>
          </div>
          <p role="status" className="mt-3 text-sm text-teal-900">
            {notice}
          </p>
          {events.map((e) => (
            <article
              className="mt-3 border-t border-slate-200 pt-3"
              key={e.sequence}
            >
              <strong>{e.name}</strong> · {e.decision}
              <p className="text-sm text-slate-600">
                {new Date(e.occurred_at).toLocaleString()}
              </p>
              <p className="break-all font-mono text-xs">{e.invocation_id}</p>
              {e.actor_id && <p className="text-xs">Reviewer {e.actor_id}</p>}
            </article>
          ))}
        </section>
      </div>
      <section className={`${card} self-start`}>
        <h2 className={title}>Agent permissions</h2>
        <select
          className={`${control} mt-4 w-full`}
          aria-label="Voice agent"
          value={agent}
          onChange={(e) => setAgent(e.target.value)}
        >
          <option value="">Select an agent</option>
          {agents.items.map((a) => (
            <option key={a.id} value={a.id}>
              {a.name}
            </option>
          ))}
        </select>
        {agents.error}
        {agent && (
          <Policies key={agent} org={org} agent={agent} admin={admin} />
        )}
      </section>
    </div>
  );
}

export default function Actions() {
  const orgs = useList<Named & { role: string }>("", "organizations");
  const [id, setID] = useState("");
  const org = orgs.items.find((o) => o.id === id) ?? orgs.items[0];
  return (
    <main className="min-h-screen bg-slate-50 text-slate-950">
      <div className="mx-auto max-w-6xl p-5 md:p-10">
        <header className="mb-8 flex flex-wrap items-end justify-between gap-5">
          <div>
            <p className="mb-2 text-xs font-semibold uppercase tracking-widest text-teal-800">
              Kegryn / Operations
            </p>
            <h1 className="text-3xl font-semibold tracking-tight">
              Voice actions
            </h1>
          </div>
          {org && (
            <select
              className={control}
              aria-label="Organization"
              value={org.id}
              onChange={(e) => setID(e.target.value)}
            >
              {orgs.items.map((o) => (
                <option key={o.id} value={o.id}>
                  {o.name}
                </option>
              ))}
            </select>
          )}
        </header>
        {org ? (
          <Workspace
            key={org.id}
            org={org.id}
            admin={org.role === "owner" || org.role === "admin"}
          />
        ) : (
          <p>{orgs.error || "An organization membership is required."}</p>
        )}
      </div>
    </main>
  );
}
