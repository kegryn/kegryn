import { VerificationCode } from "../../components/verification-code";

export interface RecoveryCodeProps {
  code: string;
}

export default function RecoveryCode(props: RecoveryCodeProps) {
  return (
    <VerificationCode
      title="Reset your Kegryn password"
      code={props.code}
      instruction="Enter this code in Kegryn to choose a new password."
      safety="If you didn’t request a reset, ignore this email. Your password has not changed."
    />
  );
}

RecoveryCode.PreviewProps = { code: "047192" } satisfies RecoveryCodeProps;
