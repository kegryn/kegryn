import { Notice } from "../../components/notice";

export interface MemberRemovedProps {
  organization: string;
  detectedAt: string;
}

export default function MemberRemoved(props: MemberRemovedProps) {
  return (
    <Notice
      title="Your organization access ended"
      message="You no longer have access to this organization or its resources."
      details={[
        ["Organization", props.organization],
        ["Time", props.detectedAt],
      ]}
      advice="Contact an organization owner if you still need access."
    />
  );
}

MemberRemoved.PreviewProps = {
  organization: "Acme Voice",
  detectedAt: "14:25 UTC on 02 Jan 2027",
} satisfies MemberRemovedProps;
