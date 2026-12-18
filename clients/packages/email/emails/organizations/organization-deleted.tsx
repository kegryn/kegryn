import { Notice } from "../../components/notice";

export interface OrganizationDeletedProps {
  organization: string;
  detectedAt: string;
}

export default function OrganizationDeleted(props: OrganizationDeletedProps) {
  return (
    <Notice
      title="Your organization was deleted"
      message="This organization is no longer available in Kegryn."
      details={[
        ["Organization", props.organization],
        ["Time", props.detectedAt],
      ]}
      advice="Contact Kegryn support immediately if you didn’t expect this change."
    />
  );
}

OrganizationDeleted.PreviewProps = {
  organization: "Acme Voice",
  detectedAt: "14:25 UTC on 02 Jan 2027",
} satisfies OrganizationDeletedProps;
