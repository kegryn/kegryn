import { Button, Heading, Text } from "react-email";
import {
  buttonStyle,
  headingStyle,
  Layout,
  textStyle,
} from "../components/layout";

export interface RuntimeUnavailableProps {
  organization: string;
  runtime: string;
  detectedAt: string;
  runtimeUrl: string;
}

export const metadata = {
  subject: "Runtime unavailable",
  fields: {
    organization: "Organization",
    runtime: "Runtime",
    detectedAt: "DetectedAt",
    runtimeUrl: "RuntimeURL",
  },
} as const satisfies {
  subject: string;
  fields: Record<keyof RuntimeUnavailableProps, string>;
};

export default function RuntimeUnavailable({
  organization,
  runtime,
  detectedAt,
  runtimeUrl,
}: RuntimeUnavailableProps) {
  return (
    <Layout preview="Runtime unavailable">
      <Heading as="h1" style={headingStyle}>
        Runtime unavailable
      </Heading>
      <Text style={textStyle}>
        The runtime {runtime} in {organization} is currently unavailable.
      </Text>
      <Text style={textStyle}>Detected at: {detectedAt}.</Text>
      <Text style={textStyle}>
        Agent sessions that depend on this runtime may be affected. Review
        runtime health and availability in your console.
      </Text>
      <Button href={runtimeUrl} style={buttonStyle}>
        Review runtime
      </Button>
    </Layout>
  );
}

RuntimeUnavailable.PreviewProps = {
  organization: "Example Organization",
  runtime: "Example runtime",
  detectedAt: "12 Dec 2026, 19:00 UTC",
  runtimeUrl: "https://example.com/console",
} satisfies RuntimeUnavailableProps;
