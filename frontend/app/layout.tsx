import { type Metadata } from "next";
import "@/app/styles/globals.css";
import "@/app/styles/enhancements.css";
import "@/app/styles/iteration-v12.css";
import "@/app/styles/feedback.css";
import "@/app/styles/interactions.css";
import "@/app/styles/modals.css";
import "@/app/styles/events-home.css";
import "@/app/styles/tournament-detail.css";
import "@/app/styles/demo.css";
import { AppProviders } from "@/app/providers";

export const metadata: Metadata = {
  title: "Phygital Core — турниры нового поколения",
  description: "Платформа фиджитал-турниров: команды, соревнования и цифровой спорт.",
  icons: {
    icon: "/favicon.png",
    shortcut: "/favicon.png",
  },
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  // Относительный NEXT_PUBLIC_API_URL (dev-стенд за прокси) отдаём браузеру до загрузки бандла.
  const apiUrl = process.env.NEXT_PUBLIC_API_URL;
  return (
    <html lang="ru">
      <body>
        {apiUrl ? (
          <script
            dangerouslySetInnerHTML={{
              __html: `window.__PHYGITAL_API_URL__=${JSON.stringify(apiUrl)}`,
            }}
          />
        ) : null}
        <AppProviders>{children}</AppProviders>
      </body>
    </html>
  );
}
