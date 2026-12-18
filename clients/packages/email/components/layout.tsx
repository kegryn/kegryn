import type { CSSProperties, ReactNode } from "react";
import { Body, Container, Head, Hr, Html, Preview, Text } from "react-email";

export const headingStyle: CSSProperties = {
  fontSize: "24px",
  fontWeight: 600,
  lineHeight: "32px",
  margin: "24px 0 16px",
};

export const textStyle: CSSProperties = {
  fontSize: "15px",
  lineHeight: "24px",
  margin: "16px 0",
};

export const buttonStyle: CSSProperties = {
  backgroundColor: "#171717",
  borderRadius: "6px",
  color: "#ffffff",
  fontSize: "15px",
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
      <Head>
        <meta name="color-scheme" content="light dark" />
        <meta name="supported-color-schemes" content="light dark" />
        <style>{`
          @media (prefers-color-scheme: dark) {
            body, .message { background-color: #16191d !important; color: #f4f5f6 !important; }
            .panel { background-color: #252b32 !important; color: #f4f5f6 !important; }
            .muted { color: #b9c2cc !important; }
            a.action, a.action span { background-color: #f4f5f6 !important; color: #16191d !important; }
            hr { border-color: #393f47 !important; }
          }
        `}</style>
      </Head>
      <Preview>{preview}</Preview>
      <Body
        style={{
          backgroundColor: "#ffffff",
          color: "#171717",
          fontFamily: "Arial, sans-serif",
        }}
      >
        <Container
          className="message"
          style={{
            maxWidth: "560px",
            width: "100%",
            boxSizing: "border-box",
            padding: "32px 20px",
            overflowWrap: "anywhere",
          }}
        >
          <Text style={{ fontSize: "20px", fontWeight: 700 }}>Kegryn</Text>
          <Hr style={{ borderColor: "#eeeeee" }} />
          {children}
          <Hr style={{ borderColor: "#eeeeee", marginTop: "32px" }} />
          <Text
            className="muted"
            style={{ color: "#626970", fontSize: "12px" }}
          >
            Kegryn · Voice infrastructure
          </Text>
        </Container>
      </Body>
    </Html>
  );
}
