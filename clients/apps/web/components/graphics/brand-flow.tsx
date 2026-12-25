export function BrandFlow() {
  return (
    <svg viewBox="0 0 640 360" className="h-auto w-full" aria-hidden="true">
      {Array.from({ length: 32 }, (_, index) => {
        const y = 25 + index * 10;
        const bend = 180 + Math.sin(index * 0.3) * 120;
        return (
          <path
            key={index}
            d={`M0 ${y} C180 ${y} 200 ${bend} 320 ${bend} S460 ${y} 640 ${y}`}
            fill="none"
            stroke={index % 5 === 0 ? "var(--signal)" : "var(--border)"}
          />
        );
      })}
      <rect
        x="220"
        y="145"
        width="200"
        height="70"
        rx="6"
        fill="var(--background)"
      />
      <text
        x="320"
        y="193"
        textAnchor="middle"
        fontSize="42"
        fontWeight="600"
        fill="var(--foreground)"
      >
        Kegryn
      </text>
    </svg>
  );
}
