import { Notice } from "../../components/notice";

export interface PasswordCreatedProps {
  detectedAt: string;
  consoleUrl: string;
}

export default function PasswordCreated(props: PasswordCreatedProps) {
  return (
    <Notice
      title="A password was added to your account"
      message="You can now sign in to Kegryn with your email address and password."
      details={[["Time", props.detectedAt]]}
      advice="If this wasn’t you, secure your email account and contact Kegryn support immediately."
      action={{ label: "Review account security", url: props.consoleUrl }}
    />
  );
}

PasswordCreated.PreviewProps = {
  detectedAt: "14:25 UTC on 02 Jan 2027",
  consoleUrl: "https://console.kegryn.com",
} satisfies PasswordCreatedProps;
