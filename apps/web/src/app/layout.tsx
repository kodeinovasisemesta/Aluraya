import type { Metadata } from "next";
import { Provider } from "@/components/ui/provider";
import "./globals.css";

export const metadata: Metadata = {
  title: { default: "Aluraya · Ruang kerja", template: "%s · Aluraya" },
  description: "Menyatukan alur layanan kesehatan.",
  robots: { index: false, follow: false }
};

export default function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return <html lang="id"><body><Provider>{children}</Provider></body></html>;
}
