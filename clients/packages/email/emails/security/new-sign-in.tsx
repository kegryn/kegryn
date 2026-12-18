import { Notice } from "../../components/notice";

export interface NewSignInProps {
  device: string;
  detectedAt: string;
  consoleUrl: string;
}

export default function NewSignIn(props: NewSignInProps) {
  return (
    <Notice
      title="New sign-in to Kegryn"
      message="Someone signed in to your Kegryn account using the device below."
      details={[
        ["Device", props.device],
        ["Time", props.detectedAt],
      ]}
      advice="If this wasn’t you, secure your email account and contact Kegryn support immediately."
      action={{ label: "Review account security", url: props.consoleUrl }}
    />
  );
}

NewSignIn.PreviewProps = {
  device: "Chrome on macOS",
  detectedAt: "14:25 UTC on 02 Jan 2027",
  consoleUrl: "https://console.kegryn.com",
} satisfies NewSignInProps;
