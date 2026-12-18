import { Notice } from "../../components/notice";

export interface SpendingLimitProps {
  organization: string;
  period: string;
  limit: string;
  detectedAt: string;
  consoleUrl: string;
}

export default function SpendingLimit(props: SpendingLimitProps) {
  return (
    <Notice
      title="Your spending limit was reached"
      message="New usage that exceeds this limit will be blocked until the period resets or an administrator raises the limit."
      details={[
        ["Organization", props.organization],
        ["Budget period", props.period],
        ["Spending limit", props.limit],
        ["Time", props.detectedAt],
      ]}
      advice="Adding credits alone does not increase a spending limit."
      action={{ label: "Review limits", url: props.consoleUrl }}
    />
  );
}

SpendingLimit.PreviewProps = {
  organization: "Acme Voice",
  period: "Daily",
  limit: "$50.00",
  detectedAt: "14:25 UTC on 02 Jan 2027",
  consoleUrl: "https://console.kegryn.com",
} satisfies SpendingLimitProps;
