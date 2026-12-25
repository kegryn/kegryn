export function TokenLifecycle() {
  return (
    <svg
      viewBox="0 0 320 144"
      className="h-auto w-full"
      role="img"
      aria-label="Illustrative credential lifecycle from issuance to expiration"
    >
      <path d="M32 72H288" stroke="var(--border)" strokeWidth="2" />
      <path d="M32 72H160" stroke="var(--signal)" strokeWidth="2" />
      <path
        d="M160 72H288"
        stroke="var(--muted-foreground)"
        strokeDasharray="4 6"
      />
      {[
        { x: 32, label: "Issued", color: "var(--signal)" },
        { x: 160, label: "Valid", color: "var(--signal)" },
        { x: 288, label: "Expired", color: "var(--muted-foreground)" },
      ].map(({ x, label, color }) => (
        <g key={label}>
          <circle cx={x} cy="72" r="5" fill={color} />
          <text
            x={x}
            y="100"
            textAnchor="middle"
            fontSize="11"
            fill="var(--foreground)"
          >
            {label}
          </text>
        </g>
      ))}
    </svg>
  );
}
