import { Heading, Text } from "react-email";
import { headingStyle, Layout, textStyle } from "./layout";

export function VerificationCode({
  code,
  title,
  instruction,
  safety,
}: {
  code: string;
  title: string;
  instruction: string;
  safety: string;
}) {
  return (
    <Layout preview={title}>
      <Heading as="h1" style={headingStyle}>
        {title}
      </Heading>
      <Text style={textStyle}>{instruction}</Text>
      <Text
        className="panel"
        style={{
          ...textStyle,
          fontFamily: "Consolas, monospace",
          fontWeight: 700,
          fontSize: 30,
          letterSpacing: 5,
          textAlign: "center",
          backgroundColor: "#f3f5f7",
          color: "#15191e",
          padding: "24px 0",
          borderRadius: 8,
        }}
      >
        {code}
      </Text>
      <Text style={textStyle}>
        This code expires in five minutes. Never share it with anyone, including
        Kegryn support.
      </Text>
      <Text style={textStyle}>{safety}</Text>
    </Layout>
  );
}
