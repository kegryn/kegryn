import { Button, Heading, Text } from "react-email";
import {
  buttonStyle,
  headingStyle,
  Layout,
  textStyle,
} from "../components/layout";

export interface OrganizationInvitationProps {
  organization: string;
  inviter: string;
  role: string;
  acceptUrl: string;
  expiry: string;
}

export const metadata = {
  subject: "You’re invited to join {{.Organization}} on Kegryn",
  fields: {
    organization: "Organization",
    inviter: "Inviter",
    role: "Role",
    acceptUrl: "AcceptURL",
    expiry: "Expiry",
  },
} as const satisfies {
  subject: string;
  fields: Record<keyof OrganizationInvitationProps, string>;
};

export default function OrganizationInvitation({
  organization,
  inviter,
  role,
  acceptUrl,
  expiry,
}: OrganizationInvitationProps) {
  return (
    <Layout preview={`Join ${organization} on Kegryn`}>
      <Heading as="h1" style={headingStyle}>
        Join {organization}
      </Heading>
      <Text style={textStyle}>
        {inviter} invited you to join <strong>{organization}</strong> on Kegryn.
      </Text>
      <Text style={textStyle}>
        Your role will be <strong>{role}</strong>.
      </Text>
      <Button href={acceptUrl} style={buttonStyle}>
        Accept invitation
      </Button>
      <Text style={textStyle}>Accept by {expiry}.</Text>
      <Text style={textStyle}>
        If you don’t recognize this organization, ignore this invitation.
      </Text>
    </Layout>
  );
}

OrganizationInvitation.PreviewProps = {
  organization: "Example Organization",
  inviter: "Example Administrator",
  role: "member",
  acceptUrl: "https://example.com/invitations/accept",
  expiry: "15:04 UTC on 02 Jan 2027",
} satisfies OrganizationInvitationProps;
