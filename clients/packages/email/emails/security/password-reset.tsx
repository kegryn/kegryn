import { Notice } from "../../components/notice";

export interface PasswordResetProps {
  detectedAt: string;
  consoleUrl: string;
}

export default function PasswordReset(props: PasswordResetProps) {
  return (
    <Notice
      title="Your Kegryn password was reset"
      message="Your password reset is complete. Kegryn signed out your existing sessions."
      details={[["Time", props.detectedAt]]}
      advice="If this wasn’t you, secure your email account and contact Kegryn support immediately."
      action={{ label: "Review account security", url: props.consoleUrl }}
    />
  );
}

PasswordReset.PreviewProps = {
  detectedAt: "14:25 UTC on 02 Jan 2027",
  consoleUrl: "https://console.kegryn.com",
} satisfies PasswordResetProps;
