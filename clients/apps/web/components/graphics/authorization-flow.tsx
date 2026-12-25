export function AuthorizationFlow() {
  return (
    <svg
      viewBox="0 0 320 270"
      className="h-auto w-full"
      role="img"
      aria-label="Conceptual authorization flow: agent request, policy evaluation, permitted scoped token or denied request, then API validation"
    >
      <g fill="none" stroke="var(--muted-foreground)">
        <path d="M108 48V76M108 116V144M108 184V212" />
        <path d="M196 96H260V144" strokeDasharray="4 4" />
      </g>
      {[
        { y: 8, label: "Agent request" },
        { y: 76, label: "Policy evaluation" },
        { y: 144, label: "Scoped token" },
        { y: 212, label: "API validation" },
      ].map(({ y, label }) => (
        <g key={label}>
          <rect
            x="20"
            y={y}
            width="176"
            height="40"
            rx="6"
            fill="var(--background)"
            stroke={y === 144 ? "var(--signal)" : "var(--border)"}
          />
          <text
            x="108"
            y={y + 24}
            textAnchor="middle"
            fontSize="13"
            fill="var(--foreground)"
          >
            {label}
          </text>
        </g>
      ))}
      <rect
        x="218"
        y="144"
        width="84"
        height="40"
        rx="6"
        fill="var(--background)"
        stroke="var(--destructive)"
      />
      <text
        x="260"
        y="168"
        textAnchor="middle"
        fontSize="12"
        fill="var(--destructive)"
      >
        Denied
      </text>
      <text
        x="144"
        y="134"
        textAnchor="middle"
        fontSize="10"
        fill="var(--signal)"
      >
        Allowed
      </text>
    </svg>
  );
}
