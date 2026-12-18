import { Notice } from "../../components/notice";

export interface CreditsAddedProps {
  organization: string;
  source: string;
  amount: string;
  detectedAt: string;
  consoleUrl: string;
}

export default function CreditsAdded(props: CreditsAddedProps) {
  return (
    <Notice
      title="Credits added to your wallet"
      message="Your Kegryn wallet received the following credits."
      details={[
        ["Organization", props.organization],
        ["Credit source", props.source],
        ["Credits added", props.amount],
        ["Time", props.detectedAt],
      ]}
      action={{ label: "View wallet", url: props.consoleUrl }}
    />
  );
}

CreditsAdded.PreviewProps = {
  organization: "Acme Voice",
  source: "Automatic recharge",
  amount: "$20.00",
  detectedAt: "14:25 UTC on 02 Jan 2027",
  consoleUrl: "https://console.kegryn.com",
} satisfies CreditsAddedProps;
