import { Notice } from "../../components/notice";

export interface PlanChangedProps {
  organization: string;
  plan: string;
  detectedAt: string;
  consoleUrl: string;
}

export default function PlanChanged(props: PlanChangedProps) {
  return (
    <Notice
      title="Your Kegryn plan changed"
      message="Your subscription change has taken effect. Check the call and seat limits for your current plan."
      details={[
        ["Organization", props.organization],
        ["Current plan", props.plan],
        ["Time", props.detectedAt],
      ]}
      action={{ label: "View plan", url: props.consoleUrl }}
    />
  );
}

PlanChanged.PreviewProps = {
  organization: "Acme Voice",
  plan: "Growth",
  detectedAt: "14:25 UTC on 02 Jan 2027",
  consoleUrl: "https://console.kegryn.com",
} satisfies PlanChangedProps;
