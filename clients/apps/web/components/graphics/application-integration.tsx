export function ApplicationIntegration() {
  return (
    <svg
      viewBox="0 0 320 180"
      className="h-auto w-full"
      role="img"
      aria-label="Conceptual integration from Kegryn to customer business APIs and applications"
    >
      <path
        d="M160 60V90H80V120M160 90H240V120"
        fill="none"
        stroke="var(--muted-foreground)"
        strokeDasharray="4 5"
      />
      {[
        { x: 160, y: 34, label: "Kegryn" },
        { x: 80, y: 144, label: "Business APIs" },
        { x: 240, y: 144, label: "Applications" },
      ].map(({ x, y, label }) => (
        <g key={label}>
          <rect
            x={x - 68}
            y={y - 24}
            width="136"
            height="48"
            rx="6"
            fill="var(--background)"
            stroke="var(--border)"
          />
          <text
            x={x}
            y={y + 4}
            textAnchor="middle"
            fontSize="12"
            fill="var(--foreground)"
          >
            {label}
          </text>
        </g>
      ))}
    </svg>
  );
}
