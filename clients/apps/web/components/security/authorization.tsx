import { Section } from "@/components/layout/section";

export function Authorization() {
  return (
    <Section
      title="Call-bound authorization"
      description="Separate model inference from the decision to grant access."
      className="border-t"
    >
      <figure className="flex flex-col gap-3 rounded-lg border bg-card p-4 md:p-8">
        <svg
          viewBox="0 0 320 392"
          className="mx-auto h-auto w-full max-w-md"
          role="img"
          aria-labelledby="authorization-title authorization-description"
        >
          <title id="authorization-title">Call-bound authorization flow</title>
          <desc id="authorization-description">
            An agent proposes an action. Policy evaluation either denies the
            request or issues a scoped credential for validation by the
            receiving service.
          </desc>
          <g fill="none" stroke="currentColor" strokeOpacity=".45">
            <path d="M120 64V100m-4-5 4 5 4-5" />
            <path d="M120 164V200m-4-5 4 5 4-5" />
            <path d="M120 264V300m-4-5 4 5 4-5" />
            <path d="M220 132H275V174m-4-5 4 5 4-5" strokeDasharray="4 4" />
          </g>
          <g fill="var(--background)" stroke="var(--border)">
            <rect x="20" y="8" width="200" height="56" rx="8" />
            <rect
              x="20"
              y="100"
              width="200"
              height="64"
              rx="8"
              stroke="var(--primary)"
            />
            <rect x="20" y="200" width="200" height="64" rx="8" />
            <rect x="20" y="300" width="200" height="64" rx="8" />
            <rect x="237" y="174" width="76" height="38" rx="6" />
          </g>
          <g
            fill="currentColor"
            textAnchor="middle"
            fontSize="12"
            fontWeight="500"
          >
            <text x="120" y="30">
              Voice agent
            </text>
            <text x="120" y="124">
              Policy evaluation
            </text>
            <text x="120" y="224">
              Ephemeral credential
            </text>
            <text x="120" y="324">
              Business API
            </text>
            <text x="275" y="197">
              Denied
            </text>
          </g>
          <g
            fill="currentColor"
            opacity=".65"
            textAnchor="middle"
            fontSize="10"
          >
            <text x="120" y="46">
              Propose tool invocation
            </text>
            <text x="120" y="140">
              Call state · Identity · Scope
            </text>
            <text x="120" y="240">
              Short-lived, task-scoped token
            </text>
            <text x="120" y="340">
              Validate before granting access
            </text>
            <text x="151" y="184">
              Permitted
            </text>
          </g>
        </svg>
        <figcaption className="text-center text-sm text-muted-foreground">
          Conceptual authorization flow. Denied requests do not receive
          credentials.
        </figcaption>
      </figure>
    </Section>
  );
}
