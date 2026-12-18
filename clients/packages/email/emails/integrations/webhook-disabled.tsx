import { Button, Heading, Text } from "react-email";
import {
  buttonStyle,
  headingStyle,
  Layout,
  textStyle,
} from "../../components/layout";

export interface WebhookDisabledProps {
  organization: string;
  endpointName: string;
  disabledAt: string;
  reason: string;
  webhookUrl: string;
}

export default function WebhookDisabled({
  organization,
  endpointName,
  disabledAt,
  reason,
  webhookUrl,
}: WebhookDisabledProps) {
  return (
    <Layout preview="Webhook endpoint disabled">
      <Heading as="h1" style={headingStyle}>
        Webhook endpoint disabled
      </Heading>
      <Text style={textStyle}>
        The webhook endpoint {endpointName} in {organization} has been disabled.
      </Text>
      <Text style={textStyle}>
        Disabled at: {disabledAt}. Reason: {reason}.
      </Text>
      <Text style={textStyle}>
        Review the endpoint configuration and delivery history before enabling
        it again.
      </Text>
      <Button className="action" href={webhookUrl} style={buttonStyle}>
        Review webhook
      </Button>
    </Layout>
  );
}

WebhookDisabled.PreviewProps = {
  organization: "Example Organization",
  endpointName: "Call events",
  disabledAt: "12 Dec 2026, 19:00 UTC",
  reason: "Repeated delivery failures",
  webhookUrl: "https://example.com/console",
} satisfies WebhookDisabledProps;
