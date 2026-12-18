import { Notice } from "../../components/notice";

export interface PaymentFailedProps {
  organization: string;
  detectedAt: string;
  consoleUrl: string;
}

export default function PaymentFailed(props: PaymentFailedProps) {
  return (
    <Notice
      title="Your subscription payment failed"
      message="Your organization could lose paid features if the payment remains unresolved."
      details={[
        ["Organization", props.organization],
        ["Time", props.detectedAt],
      ]}
      advice="Review your payment method and check the subscription status."
      action={{ label: "Review subscription", url: props.consoleUrl }}
    />
  );
}

PaymentFailed.PreviewProps = {
  organization: "Acme Voice",
  detectedAt: "14:25 UTC on 02 Jan 2027",
  consoleUrl: "https://console.kegryn.com",
} satisfies PaymentFailedProps;
