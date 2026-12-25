export function InfrastructureTopology() {
  return (
    <svg
      viewBox="0 0 360 260"
      className="h-auto w-full"
      role="img"
      aria-label="Conceptual topology connecting Kegryn to customer-selected SIP, model and storage providers"
    >
      <g fill="none" stroke="var(--muted-foreground)" strokeDasharray="4 5">
        <path d="M180 58V100M180 160V185H90V202M180 185H270V202" />
      </g>
      {[
        { x: 180, y: 34, title: "SIP carrier", label: "BYOC" },
        { x: 90, y: 226, title: "AI models", label: "BYOM" },
        { x: 270, y: 226, title: "Audio storage", label: "BYOS" },
      ].map(({ x, y, title, label }) => (
        <g key={label}>
          <rect
            x={x - 72}
            y={y - 24}
            width="144"
            height="48"
            rx="6"
            fill="var(--background)"
            stroke="var(--border)"
          />
          <text
            x={x}
            y={y - 2}
            textAnchor="middle"
            fontSize="13"
            fill="var(--foreground)"
          >
            {title}
          </text>
          <text
            x={x}
            y={y + 14}
            textAnchor="middle"
            fontSize="10"
            fill="var(--muted-foreground)"
          >
            {label}
          </text>
        </g>
      ))}
      <rect
        x="108"
        y="100"
        width="144"
        height="60"
        rx="8"
        fill="var(--card)"
        stroke="var(--muted-foreground)"
      />
      <text
        x="180"
        y="126"
        textAnchor="middle"
        fontSize="16"
        fill="var(--foreground)"
      >
        Kegryn
      </text>
      <text
        x="180"
        y="143"
        textAnchor="middle"
        fontSize="11"
        fill="var(--muted-foreground)"
      >
        Runtime
      </text>
    </svg>
  );
}
