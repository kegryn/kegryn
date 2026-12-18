import { Notice } from "../../components/notice";

export interface AccountDisabledProps {
  detectedAt: string;
}

export default function AccountDisabled(props: AccountDisabledProps) {
  return (
    <Notice
      title="Your Kegryn account is disabled"
      message="You can no longer sign in to Kegryn."
      details={[["Time", props.detectedAt]]}
      advice="Contact Kegryn support if you believe this happened in error."
    />
  );
}

AccountDisabled.PreviewProps = {
  detectedAt: "14:25 UTC on 02 Jan 2027",
} satisfies AccountDisabledProps;
