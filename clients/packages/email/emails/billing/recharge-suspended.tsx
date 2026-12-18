import { Notice } from "../../components/notice";

export interface RechargeSuspendedProps {
  organization: string;
  detectedAt: string;
  consoleUrl: string;
}

export default function RechargeSuspended(props: RechargeSuspendedProps) {
  return (
    <Notice
      title="Automatic recharge is suspended"
      message="Kegryn will not automatically purchase credits while recharge is suspended."
      details={[
        ["Organization", props.organization],
        ["Time", props.detectedAt],
      ]}
      advice="Check your balance and add credits manually if needed."
      action={{ label: "Review recharge settings", url: props.consoleUrl }}
    />
  );
}

RechargeSuspended.PreviewProps = {
  organization: "Acme Voice",
  detectedAt: "14:25 UTC on 02 Jan 2027",
  consoleUrl: "https://console.kegryn.com",
} satisfies RechargeSuspendedProps;
