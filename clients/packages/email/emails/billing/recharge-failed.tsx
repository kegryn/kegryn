import { Notice } from "../../components/notice";

export interface RechargeFailedProps {
  organization: string;
  amount: string;
  detectedAt: string;
  consoleUrl: string;
}

export default function RechargeFailed(props: RechargeFailedProps) {
  return (
    <Notice
      title="Automatic recharge failed"
      message="Kegryn couldn’t add credits automatically."
      details={[
        ["Organization", props.organization],
        ["Attempted recharge", props.amount],
        ["Time", props.detectedAt],
      ]}
      advice="Check your payment method and remaining balance before placing more calls."
      action={{ label: "Review payment settings", url: props.consoleUrl }}
    />
  );
}

RechargeFailed.PreviewProps = {
  organization: "Acme Voice",
  amount: "$20.00",
  detectedAt: "14:25 UTC on 02 Jan 2027",
  consoleUrl: "https://console.kegryn.com",
} satisfies RechargeFailedProps;
