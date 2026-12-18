import { Notice } from "../../components/notice";

export interface OwnershipTransferredProps {
  organization: string;
  name: string;
  detectedAt: string;
  consoleUrl: string;
}

export default function OwnershipTransferred(props: OwnershipTransferredProps) {
  return (
    <Notice
      title="Organization ownership changed"
      message="The organization has a new owner. Review the change and confirm that the right people have access."
      details={[
        ["Organization", props.organization],
        ["New owner", props.name],
        ["Time", props.detectedAt],
      ]}
      action={{ label: "Review members", url: props.consoleUrl }}
    />
  );
}

OwnershipTransferred.PreviewProps = {
  organization: "Acme Voice",
  name: "Alex Chen",
  detectedAt: "14:25 UTC on 02 Jan 2027",
  consoleUrl: "https://console.kegryn.com",
} satisfies OwnershipTransferredProps;
