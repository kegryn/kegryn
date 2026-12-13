import type { CSSProperties, ReactNode } from "react";
import { Body, Container, Head, Hr, Html, Preview, Text } from "react-email";

export const headingStyle: CSSProperties = {
  fontSize: "24px",
  fontWeight: 600,
  lineHeight: "32px",
  margin: "24px 0 16px",
};

export const textStyle: CSSProperties = {
  fontSize: "14px",
  lineHeight: "24px",
  margin: "16px 0",
};

export const buttonStyle: CSSProperties = {
  backgroundColor: "#171717",
  borderRadius: "6px",
  color: "#ffffff",
  fontSize: "14px",
  fontWeight: 600,
  padding: "12px 20px",
  textDecoration: "none",
};

export function Layout({
  children,
  preview,
}: {
  children: ReactNode;
  preview: string;
}) {
  return (
    <Html lang="en">
      <Head />
      <Preview>{preview}</Preview>
      <Body
        style={{
          backgroundColor: "#ffffff",
          color: "#171717",
          fontFamily: "Arial, sans-serif",
        }}
      >
        <Container style={{ maxWidth: "560px", padding: "32px 16px" }}>
          <Text style={{ fontSize: "20px", fontWeight: 700 }}>Kegryn</Text>
          <Hr style={{ borderColor: "#eeeeee" }} />
          {children}
          <Hr style={{ borderColor: "#eeeeee", marginTop: "32px" }} />
          <Text style={{ color: "#737373", fontSize: "12px" }}>
            Kegryn · Infrastructure for autonomous voice agents
          </Text>
        </Container>
      </Body>
    </Html>
  );
}
