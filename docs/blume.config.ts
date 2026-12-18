import { defineConfig } from "blume";

const repository = "https://github.com/Aniket-508/openui-mygo";

export default defineConfig({
  title: "OpenUI for MyGo",
  description: "Render OpenUI Lang as native, interactive MyGo widgets in Go.",
  content: { root: "content" },
  deployment: { site: "https://openui-mygo.vercel.app" },
  logo: {
    image: { light: "/openui-logo-wordmark.svg", alt: "OpenUI" },
    text: "for MyGo",
  },
  navigation: {
    actions: [{ label: "GitHub", href: repository }],
    cta: { label: "Playground", href: "/playground/" },
    sidebar: [
      { label: "Get started", items: ["/", "/quickstart"] },
      { label: "Go integration", items: ["/embedding", "/custom-components", "/streaming", "/actions", "/theme"] },
      { label: "Reference", items: ["/components", "/system-prompt"] },
    ],
  },
  footer: {
    links: [
      { label: "Playground", href: "/playground/" },
      { label: "MyGo", href: "https://github.com/egoist/mygo" },
      { label: "openui-go docs", href: "https://openui-go.vercel.app" },
      { label: "OpenUI", href: "https://www.openui.com/" },
    ],
    socials: { github: repository },
  },
  theme: {
    mode: "light",
    toggle: false,
    background: "#ffffff",
    accent: "#18181b",
    radius: "md",
    fonts: { display: "inter", body: "inter", mono: "jetbrains-mono" },
  },
  markdown: { imageZoom: true, code: { wrap: true, icons: false } },
});
