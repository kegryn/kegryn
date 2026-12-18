import { Notice } from "../../components/notice";

export interface EmailChangedProps {
  detectedAt: string;
  consoleUrl: string;
}

export default function EmailChanged(props: EmailChangedProps) {
  return (
    <Notice
      title="Your Kegryn email address changed"
      message="The email address used to sign in to your account was updated."
      details={[["Time", props.detectedAt]]}
      advice="If this wasn’t you, secure your email account and contact Kegryn support immediately."
      action={{ label: "Review account security", url: props.consoleUrl }}
    />
  );
}

EmailChanged.PreviewProps = {
  detectedAt: "14:25 UTC on 02 Jan 2027",
  consoleUrl: "https://console.kegryn.com",
} satisfies EmailChangedProps;
