import { Button, Heading, render, Text } from "react-email";
import {
  buttonStyle,
  headingStyle,
  Layout,
  textStyle,
} from "../../components/layout";

export interface MagicLinkProps {
  url: string;
  expiresInMinutes: number;
}

export default function MagicLink({ url, expiresInMinutes }: MagicLinkProps) {
  return (
    <Layout preview="Use this link to sign in to your Kegryn account.">
      <Heading as="h1" style={headingStyle}>
        Sign in to Kegryn
      </Heading>
      <Text style={textStyle}>
        Your sign-in link expires in {expiresInMinutes} minutes. Keep it
        private.
      </Text>
      <Button href={url} style={buttonStyle}>
        Sign in to Kegryn
      </Button>
      <Text style={textStyle}>
        If you didn’t request this link, you can ignore this email.
      </Text>
    </Layout>
  );
}

MagicLink.PreviewProps = {
  url: "https://example.com/sign-in",
  expiresInMinutes: 5,
} satisfies MagicLinkProps;

export async function renderMagicLink(props: MagicLinkProps) {
  return {
    subject: "Sign in to Kegryn",
    html: await render(<MagicLink {...props} />),
  };
}
