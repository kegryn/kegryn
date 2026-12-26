export function Waveform() {
  return (
    <svg
      viewBox="0 0 320 96"
      className="h-auto w-full"
      role="img"
      aria-label="Illustrative voice activity waveform"
    >
      <path d="M0 48H320" stroke="var(--border)" />
      {Array.from({ length: 64 }, (_, index) => {
        const x = index * 5 + 1;
        const height =
          4 + Math.abs(Math.sin(index * 0.49) * Math.cos(index * 0.17)) * 76;
        return (
          <rect
            key={x}
            x={x}
            y={48 - height / 2}
            width="2"
            height={height}
            rx="1"
            fill="var(--signal)"
          />
        );
      })}
    </svg>
  );
}
