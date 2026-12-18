import { Notice } from "../../components/notice";

export interface BalanceExhaustedProps {
  organization: string;
  detectedAt: string;
  consoleUrl: string;
}

export default function BalanceExhausted(props: BalanceExhaustedProps) {
  return (
    <Notice
      title="Your Kegryn credits have run out"
      message="New calls may be blocked and active calls may end when their reserved credits run out."
      details={[
        ["Organization", props.organization],
        ["Time", props.detectedAt],
      ]}
      action={{ label: "Add credits", url: props.consoleUrl }}
    />
  );
}

BalanceExhausted.PreviewProps = {
  organization: "Acme Voice",
  detectedAt: "14:25 UTC on 02 Jan 2027",
  consoleUrl: "https://console.kegryn.com",
} satisfies BalanceExhaustedProps;
