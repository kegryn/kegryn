"use client";
import { useEffect, useRef, useState } from "react";

export default function VerifyPage() {
  const started = useRef(false);
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    if (started.current) return;
    started.current = true;
    const code = location.hash.slice(1);
    history.replaceState(null, "", "/verify");
    fetch("/api/v1/auth/flow", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        action: "exchange",
        code,
        redirectURI: location.origin + "/verify",
      }),
    })
      .then(async (res) => {
        if (res.ok && (await res.json()).state === "completed")
          location.replace("/");
        else setFailed(true);
      })
      .catch(() => setFailed(true));
  }, []);
  return (
    <main className="m-auto">
      {failed ? <a href="/login">Sign in again</a> : "Finishing sign-in…"}
    </main>
  );
}
