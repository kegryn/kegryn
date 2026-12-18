import { Notice } from "../../components/notice";

export interface LowBalanceProps {
  organization: string;
  amount: string;
  detectedAt: string;
  consoleUrl: string;
}

export default function LowBalance(props: LowBalanceProps) {
  return (
    <Notice
      title="Your Kegryn credits are running low"
      message="Your available balance fell below the low balance threshold."
      details={[
        ["Organization", props.organization],
        ["Available credits", props.amount],
        ["Time", props.detectedAt],
      ]}
      advice="Add credits before the balance runs out to keep calls running."
      action={{ label: "Add credits", url: props.consoleUrl }}
    />
  );
}

LowBalance.PreviewProps = {
  organization: "Acme Voice",
  amount: "$4.72",
  detectedAt: "14:25 UTC on 02 Jan 2027",
  consoleUrl: "https://console.kegryn.com",
} satisfies LowBalanceProps;
