import { VerificationCode } from "../../components/verification-code";

export interface VerifyEmailProps {
  code: string;
}

export default function VerifyEmail(props: VerifyEmailProps) {
  return (
    <VerificationCode
      title="Verify your email address"
      code={props.code}
      instruction="Enter this code in Kegryn to verify your email and continue creating your account."
      safety="If you didn’t start signing up, ignore this email."
    />
  );
}

VerifyEmail.PreviewProps = { code: "047192" } satisfies VerifyEmailProps;
