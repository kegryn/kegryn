import { Notice } from "../../components/notice";

export interface RoleChangedProps {
  organization: string;
  role: string;
  detectedAt: string;
  consoleUrl: string;
}

export default function RoleChanged(props: RoleChangedProps) {
  return (
    <Notice
      title="Your organization role changed"
      message="Your new role determines which resources and settings you can manage."
      details={[
        ["Organization", props.organization],
        ["Your new role", props.role],
        ["Time", props.detectedAt],
      ]}
      action={{ label: "Open organization", url: props.consoleUrl }}
    />
  );
}

RoleChanged.PreviewProps = {
  organization: "Acme Voice",
  role: "Administrator",
  detectedAt: "14:25 UTC on 02 Jan 2027",
  consoleUrl: "https://console.kegryn.com",
} satisfies RoleChangedProps;
