import Link from "next/link";

export default function Home() {
  return (
    <div>
      <h1>hello world!</h1>
      <p>welcome to kegryn</p>
      <Link href="/actions">Review voice actions</Link>
    </div>
  );
}
