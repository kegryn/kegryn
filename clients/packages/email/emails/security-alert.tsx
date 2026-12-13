import { Button, Heading, Text } from "react-email";
import {
  buttonStyle,
  headingStyle,
  Layout,
  textStyle,
} from "../components/layout";

export interface SecurityAlertProps {
  organization: string;
  event: string;
  detectedAt: string;
  securityUrl: string;
}

export const metadata = {
  subject: "Security alert",
  fields: {
    organization: "Organization",
    event: "Event",
    detectedAt: "DetectedAt",
    securityUrl: "SecurityURL",
  },
} as const satisfies {
  subject: string;
  fields: Record<keyof SecurityAlertProps, string>;
};

export default function SecurityAlert({
  organization,
  event,
  detectedAt,
  securityUrl,
}: SecurityAlertProps) {
  return (
    <Layout preview="Security alert">
      <Heading as="h1" style={headingStyle}>
        Security alert
      </Heading>
      <Text style={textStyle}>
        A security event was detected in {organization}.
      </Text>
      <Text style={textStyle}>
        Event: {event}. Detected at: {detectedAt}.
      </Text>
      <Text style={textStyle}>
        Review the activity in your console. If you do not recognize it, contact
        your organization administrator.
      </Text>
      <Button href={securityUrl} style={buttonStyle}>
        Review security activity
      </Button>
    </Layout>
  );
}

SecurityAlert.PreviewProps = {
  organization: "Example Organization",
  event: "Unexpected credential activity",
  detectedAt: "12 Dec 2026, 19:00 UTC",
  securityUrl: "https://example.com/console",
} satisfies SecurityAlertProps;
