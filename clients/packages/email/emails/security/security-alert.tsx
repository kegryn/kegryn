import { Notice } from "../../components/notice";

export interface SecurityAlertProps {
  organization: string;
  event: string;
  detectedAt: string;
  securityUrl: string;
}

export default function SecurityAlert({
  organization,
  event,
  detectedAt,
  securityUrl,
}: SecurityAlertProps) {
  return (
    <Notice
      title="Review security activity"
      message="Kegryn detected a security event in your organization."
      details={[
        ["Organization", organization],
        ["Activity", event],
        ["Time", detectedAt],
      ]}
      advice="If you don’t recognize the activity, contact your organization administrator immediately."
      action={{ label: "Review security activity", url: securityUrl }}
    />
  );
}

SecurityAlert.PreviewProps = {
  organization: "Example Organization",
  event: "Unexpected credential activity",
  detectedAt: "12 Dec 2026, 19:00 UTC",
  securityUrl: "https://example.com/console",
} satisfies SecurityAlertProps;
