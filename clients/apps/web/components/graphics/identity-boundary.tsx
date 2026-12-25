export function IdentityBoundary() {
  return (
    <svg
      viewBox="0 0 320 240"
      className="h-auto w-full"
      role="img"
      aria-label="Conceptual identity boundary around a scoped credential"
    >
      {[42, 68, 94].map((radius) => (
        <circle
          key={radius}
          cx="160"
          cy="120"
          r={radius}
          fill="none"
          stroke="var(--border)"
        />
      ))}
      <circle
        cx="160"
        cy="120"
        r="68"
        fill="none"
        stroke="var(--signal)"
        strokeDasharray="4 8"
      />
      <path
        d="M160 91l24 10v21c0 15-10 25-24 32-14-7-24-17-24-32v-21z"
        fill="var(--card)"
        stroke="var(--signal)"
        strokeWidth="2"
      />
      <path
        d="m149 121 8 8 15-17"
        fill="none"
        stroke="var(--signal)"
        strokeWidth="2"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  );
}
