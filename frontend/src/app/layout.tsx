import type { Metadata } from "next";

import "./globals.css";

export const metadata: Metadata = {
  title: "Uptime Up",
  description: "Authentication for Uptime Up",
};

export default function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return (
    <html lang="ru">
      <body>{children}</body>
    </html>
  );
}
