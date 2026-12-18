import { Notice } from "../../components/notice";

export interface WelcomeProps {
  consoleUrl: string;
}

export default function Welcome(props: WelcomeProps) {
  return (
    <Notice
      title="Welcome to Kegryn"
      message="Your email is verified. Open the console to set up your organization and configure your first voice agent."
      action={{ label: "Open console", url: props.consoleUrl }}
    />
  );
}

Welcome.PreviewProps = {
  consoleUrl: "https://console.kegryn.com",
} satisfies WelcomeProps;
