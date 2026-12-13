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
        {inviter} invited you to join {organization} on Kegryn as a {role}.
      </Text>
      <Button href={acceptUrl} style={buttonStyle}>
        Accept invitation
      </Button>
      <Text style={textStyle}>This invitation expires {expiry}.</Text>
      <Text style={textStyle}>
        If you were not expecting this invitation, you can ignore this email.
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
