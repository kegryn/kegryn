export function Documentation() {
  return (
    <svg
      viewBox="0 0 320 240"
      className="h-auto w-full"
      role="img"
      aria-label="Illustration of documentation pages"
    >
      <rect
        x="76"
        y="32"
        width="144"
        height="168"
        rx="8"
        fill="var(--background)"
        stroke="var(--border)"
      />
      <rect
        x="100"
        y="48"
        width="144"
        height="168"
        rx="8"
        fill="var(--card)"
        stroke="var(--muted-foreground)"
      />
      <path
        d="M120 76H184M120 96H224M120 112H208M120 128H224M120 184H192"
        fill="none"
        stroke="var(--muted-foreground)"
        strokeWidth="2"
        strokeLinecap="round"
      />
      <rect
        x="120"
        y="144"
        width="104"
        height="24"
        rx="4"
        fill="var(--background)"
        stroke="var(--border)"
      />
      <path
        d="m132 151 6 5-6 5m16 0h16"
        fill="none"
        stroke="var(--signal)"
        strokeWidth="2"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  );
}
