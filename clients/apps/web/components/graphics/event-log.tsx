const events = [
  { event: "Call context", status: "Verified", allowed: true },
  { event: "Policy evaluation", status: "Allowed", allowed: true },
  { event: "Scoped credential", status: "Issued", allowed: true },
  { event: "Out-of-scope request", status: "Denied", allowed: false },
];

export function EventLog() {
  return (
    <div className="flex flex-col gap-3 font-mono text-xs">
      <p className="text-muted-foreground">Illustrative authorization events</p>
      <ul className="divide-y">
        {events.map(({ event, status, allowed }) => (
          <li
            key={event}
            className="flex flex-wrap items-center justify-between gap-2 py-3"
          >
            <span>{event}</span>
            <span className={allowed ? "text-signal" : "text-destructive"}>
              {status}
            </span>
          </li>
        ))}
      </ul>
    </div>
  );
}
