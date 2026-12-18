import { Notice } from "../../components/notice";

export interface SpendingWarningProps {
  organization: string;
  period: string;
  amount: string;
  limit: string;
  detectedAt: string;
  consoleUrl: string;
}

export default function SpendingWarning(props: SpendingWarningProps) {
  return (
    <Notice
      title="You’re approaching your spending limit"
      message="Your organization is close to its spending limit. Active reservations count toward this limit."
      details={[
        ["Organization", props.organization],
        ["Budget period", props.period],
        ["Usage and reservations", props.amount],
        ["Spending limit", props.limit],
        ["Time", props.detectedAt],
      ]}
      advice="Review usage before new calls are blocked."
      action={{ label: "Review limits", url: props.consoleUrl }}
    />
  );
}

SpendingWarning.PreviewProps = {
  organization: "Acme Voice",
  period: "Daily",
  amount: "$46.80",
  limit: "$50.00",
  detectedAt: "14:25 UTC on 02 Jan 2027",
  consoleUrl: "https://console.kegryn.com",
} satisfies SpendingWarningProps;
