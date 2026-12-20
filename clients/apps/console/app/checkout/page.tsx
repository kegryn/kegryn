"use client";

import Script from "next/script";
import { useState } from "react";

type PaddleClient = {
  Environment: { set: (environment: "sandbox") => void };
  Initialize: (options: { token: string }) => void;
};

function initialize() {
  const token = process.env.NEXT_PUBLIC_PADDLE_CLIENT_TOKEN;
  const paddle = (window as Window & { Paddle?: PaddleClient }).Paddle;
  const ids = new URLSearchParams(window.location.search).getAll("_ptxn");
  if (
    !paddle ||
    !token ||
    !/^(test|live)_/.test(token) ||
    ids.length !== 1 ||
    !/^txn_[a-z0-9]{26}$/.test(ids[0])
  ) {
    return false;
  }
  if (token.startsWith("test_")) paddle.Environment.set("sandbox");
  // Paddle.js opens the transaction from the default payment link.
  paddle.Initialize({ token });
  return true;
}

export default function CheckoutPage() {
  const [failed, setFailed] = useState(false);
  return (
    <main className="mx-auto my-auto max-w-md p-6">
      <h1 className="text-xl font-semibold">Kegryn checkout</h1>
      <p role="status">
        {failed
          ? "Checkout is unavailable. Return to billing to try again."
          : "Complete your payment in the secure Paddle checkout."}
      </p>
      <a className="underline" href="/billing">
        Return to billing
      </a>
      <Script
        src="https://cdn.paddle.com/paddle/v2/paddle.js"
        onLoad={() => setFailed(!initialize())}
        onError={() => setFailed(true)}
      />
    </main>
  );
}
