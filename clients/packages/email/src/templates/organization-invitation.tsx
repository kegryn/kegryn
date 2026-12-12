import { Button, Heading, Preview, Text } from "@react-email/components";
import { Layout } from "../components/layout";

export interface OrganizationInvitationProps {
	organization: string;
	inviter: string;
	role: string;
	acceptUrl: string;
	expiry: string;
}

export default function OrganizationInvitation({
	organization,
	inviter,
	role,
	acceptUrl,
	expiry,
}: OrganizationInvitationProps) {
	return (
		<Layout>
			<Preview>Join {organization} on Kegryn</Preview>
			<Heading as="h1">Join {organization}</Heading>
			<Text>{inviter} invited you to join {organization} on Kegryn as a {role}.</Text>
			<Button href={acceptUrl} style={{ backgroundColor: "#171717", color: "#ffffff", borderRadius: "6px", padding: "12px 20px" }}>Accept invitation</Button>
			<Text>This invitation expires {expiry}.</Text>
			<Text>If you were not expecting this invitation, you can ignore this email.</Text>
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
