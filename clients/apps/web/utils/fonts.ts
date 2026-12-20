import { Instrument_Sans, JetBrains_Mono } from "next/font/google";

export const fontSans = Instrument_Sans({
  variable: "--font-sans",
  subsets: ["latin"],
});

export const fontMono = JetBrains_Mono({
  variable: "--font-mono",
  subsets: ["latin"],
});
