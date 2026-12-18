import { Button, Heading, Section, Text } from "react-email";
import { buttonStyle, headingStyle, Layout, textStyle } from "./layout";

interface NoticeProps {
  title: string;
  message: string;
  details?: [string, string][];
  advice?: string;
  action?: { label: string; url: string };
}
export function Notice({
  title,
  message,
  details,
  advice,
  action,
}: NoticeProps) {
  return (
    <Layout preview={title}>
      <Heading as="h1" style={headingStyle}>
        {title}
      </Heading>
      <Text style={textStyle}>{message}</Text>
      {details && (
        <Section
          className="panel"
          style={{
            backgroundColor: "#f4f6f8",
            color: "#18212a",
            borderRadius: 8,
            padding: "8px 18px",
            margin: "20px 0",
          }}
        >
          {details.map(([label, value]) => (
            <Text
              key={label}
              style={{
                ...textStyle,
                margin: "10px 0",
                overflowWrap: "anywhere",
              }}
            >
              <span className="muted" style={{ color: "#526170" }}>
                {label}
              </span>
              <br />
              <strong>{value}</strong>
            </Text>
          ))}
        </Section>
      )}
      {advice && <Text style={textStyle}>{advice}</Text>}
      {action && (
        <Button className="action" href={action.url} style={buttonStyle}>
          {action.label}
        </Button>
      )}
    </Layout>
  );
}
