import { GetStarted } from "@/components/home/get-started";
import { Hero } from "@/components/home/hero";
import { Product } from "@/components/home/product";
import { Providers } from "@/components/home/providers";

export default function HomePage() {
  return (
    <main>
      <Hero />
      <Providers />
      <Product />
      <GetStarted />
    </main>
  );
}
