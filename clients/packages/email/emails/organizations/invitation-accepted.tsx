import { Notice } from "../../components/notice";

export interface InvitationAcceptedProps {
  organization: string;
  name: string;
  detectedAt: string;
  consoleUrl: string;
}

export default function InvitationAccepted(props: InvitationAcceptedProps) {
  return (
    <Notice
      title="Your invitation was accepted"
      message="The person you invited has joined your organization."
      details={[
        ["Organization", props.organization],
        ["Member", props.name],
        ["Time", props.detectedAt],
      ]}
      action={{ label: "Review members", url: props.consoleUrl }}
    />
  );
}

InvitationAccepted.PreviewProps = {
  organization: "Acme Voice",
  name: "Alex Chen",
  detectedAt: "14:25 UTC on 02 Jan 2027",
  consoleUrl: "https://console.kegryn.com",
} satisfies InvitationAcceptedProps;
