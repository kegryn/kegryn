import { VerificationCode } from "../../components/verification-code";

export interface LoginCodeProps {
  code: string;
}

export default function LoginCode(props: LoginCodeProps) {
  return (
    <VerificationCode
      title="Sign in to Kegryn"
      code={props.code}
      instruction="Enter this code in the Kegryn window where you started signing in."
      safety="If you didn’t request a sign-in code, ignore this email."
    />
  );
}

LoginCode.PreviewProps = { code: "047192" } satisfies LoginCodeProps;
