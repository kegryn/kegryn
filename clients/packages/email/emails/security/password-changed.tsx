import { Notice } from "../../components/notice";

export interface PasswordChangedProps {
  detectedAt: string;
  consoleUrl: string;
}

export default function PasswordChanged(props: PasswordChangedProps) {
  return (
    <Notice
      title="Your Kegryn password changed"
      message="Your account password was updated. Use the new password the next time you sign in."
      details={[["Time", props.detectedAt]]}
      advice="If this wasn’t you, secure your email account and contact Kegryn support immediately."
      action={{ label: "Review account security", url: props.consoleUrl }}
    />
  );
}

PasswordChanged.PreviewProps = {
  detectedAt: "14:25 UTC on 02 Jan 2027",
  consoleUrl: "https://console.kegryn.com",
} satisfies PasswordChangedProps;
