"use client";

import { buttonVariants } from "@kegryn/ui/components/button";
import { Card, CardFooter, CardHeader } from "@kegryn/ui/components/card";
import { Container } from "@kegryn/ui/components/layout";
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
    <main className="my-auto py-section">
      <Container width="compact">
        <Card>
          <CardHeader>
            <h1 className="text-heading font-semibold">Kegryn checkout</h1>
            <p
              role="status"
              className={failed ? "text-danger-ink" : "text-muted-foreground"}
            >
              {failed
                ? "Checkout is unavailable. Return to billing to try again."
                : "Complete your payment in the secure Paddle checkout."}
            </p>
          </CardHeader>
          <CardFooter>
            <a
              className={buttonVariants({ variant: "outline" })}
              href="/billing"
            >
              Return to billing
            </a>
          </CardFooter>
        </Card>
      </Container>
      <Script
        src="https://cdn.paddle.com/paddle/v2/paddle.js"
        onLoad={() => setFailed(!initialize())}
        onError={() => setFailed(true)}
      />
    </main>
  );
}
