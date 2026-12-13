import { Heading, Text } from "react-email";
import { headingStyle, Layout, textStyle } from "../components/layout";

export interface AccountDeletionProps {
  name: string;
  deletedAt: string;
}

export const metadata = {
  subject: "Account deletion confirmed",
  fields: { name: "Name", deletedAt: "DeletedAt" },
} as const satisfies {
  subject: string;
  fields: Record<keyof AccountDeletionProps, string>;
};

export default function AccountDeletion({
  name,
  deletedAt,
}: AccountDeletionProps) {
  return (
    <Layout preview="Account deletion confirmed">
      <Heading as="h1" style={headingStyle}>
        Account deletion confirmed
      </Heading>
      <Text style={textStyle}>
        Hello {name}, your Kegryn account deletion has been completed.
      </Text>
      <Text style={textStyle}>Deleted at: {deletedAt}.</Text>
      <Text style={textStyle}>
        If you did not request this deletion, contact Kegryn support.
      </Text>
    </Layout>
  );
}

AccountDeletion.PreviewProps = {
  name: "Example User",
  deletedAt: "12 Dec 2026, 19:00 UTC",
} satisfies AccountDeletionProps;
