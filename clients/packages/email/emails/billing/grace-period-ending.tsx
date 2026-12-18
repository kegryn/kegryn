import { Notice } from "../../components/notice";

export interface GracePeriodEndingProps {
  organization: string;
  graceEndsAt: string;
  detectedAt: string;
  consoleUrl: string;
}

export default function GracePeriodEnding(props: GracePeriodEndingProps) {
  return (
    <Notice
      title="Your subscription grace period ends soon"
      message="Your organization may lose paid features at the end of the grace period."
      details={[
        ["Organization", props.organization],
        ["Grace period ends", props.graceEndsAt],
        ["Time", props.detectedAt],
      ]}
      advice="Resolve the outstanding payment before the deadline."
      action={{ label: "Review subscription", url: props.consoleUrl }}
    />
  );
}

GracePeriodEnding.PreviewProps = {
  organization: "Acme Voice",
  graceEndsAt: "14:25 UTC on 05 Jan 2027",
  detectedAt: "14:25 UTC on 02 Jan 2027",
  consoleUrl: "https://console.kegryn.com",
} satisfies GracePeriodEndingProps;
