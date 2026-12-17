import { Heading, Text } from "react-email";
import { headingStyle, Layout, textStyle } from "../components/layout";

export default function VerificationCode({ code }: { code: string }) {
  return (
    <Layout preview="Your Kegryn verification code">
      <Heading as="h1" style={headingStyle}>
        Verify your email
      </Heading>
      <Text style={textStyle}>
        Enter this code in Kegryn within five minutes.
      </Text>
      <Text style={{ ...textStyle, fontSize: 28, letterSpacing: 5 }}>
        {code}
      </Text>
      <Text style={textStyle}>
        Never share this code. If you didn’t request it, ignore this email.
      </Text>
    </Layout>
  );
}
