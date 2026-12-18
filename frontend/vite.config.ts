import { existsSync, readFileSync } from "node:fs";
import vinext from "vinext";
import { defineConfig, type Plugin } from "vite";
import { resolveBuildApiUrl } from "./scripts/api-target.mjs";
import { readExecutionProfile } from "./scripts/execution-profile.mjs";

type HostingConfig = { d1?: string | null; r2?: string | null };
const hostingPath = new URL("./hosting.local.json", import.meta.url);
const pluginPath = new URL("./build/sites-vite-plugin.ts", import.meta.url);
const hostingConfig: HostingConfig = existsSync(hostingPath)
  ? JSON.parse(readFileSync(hostingPath, "utf8")) as HostingConfig
  : { d1: null, r2: null };

const PLACEHOLDER_DATABASE_ID = "00000000-0000-4000-8000-000000000000";
const managedLinux = readExecutionProfile() === "managed-linux";

const stableLinkNavigation: Plugin = {
  name: "phygital-stable-link-navigation",
  enforce: "pre",
  transform(code, id) {
    if (!/\/vinext\/dist\/shims\/(link|navigation)\.js$/.test(id.replaceAll("\\", "/"))) return;
    const imports: string[] = [];
    const rewritten = code.replace(/import\("(\.\.?\/[^"\n]+)"\)/g, (_, source: string) => {
      const alias = `stableRuntime${imports.length}`;
      imports.push(`import * as ${alias} from ${JSON.stringify(source)};`);
      return `Promise.resolve(${alias})`;
    });
    if (!imports.length) return;
    return {
      code: rewritten.replace(/^("use client";\s*)?/, match => `${match}${imports.join("\n")}\n`),
      map: null,
    };
  },
};

export default defineConfig(async ({ command }) => {
  const apiUrl = resolveBuildApiUrl(command, process.env.PHYGITAL_RELEASE, process.env.NEXT_PUBLIC_API_URL);
  process.env.CLOUDFLARE_CF_FETCH_ENABLED ??= "false";
  process.env.WRANGLER_SEND_METRICS ??= "false";
  process.env.WRANGLER_WRITE_LOGS ??= "false";
  process.env.WRANGLER_LOG_PATH ??= ".wrangler/logs";
  process.env.WRANGLER_REGISTRY_PATH ??= ".wrangler/dev-registry";
  process.env.MINIFLARE_REGISTRY_PATH ??= ".wrangler/registry";
  const { cloudflare } = await import("@cloudflare/vite-plugin");
  const plugins: Plugin[] = [stableLinkNavigation, ...(vinext() as Plugin[])];
  if (existsSync(pluginPath)) {
    const sitesPlugin = await import(pluginPath.href) as { sites: (options: { mockAuth: boolean }) => Plugin };
    plugins.push(sitesPlugin.sites({ mockAuth: !managedLinux }));
  }
  plugins.push(...(cloudflare({ viteEnvironment:{name:"rsc",childEnvironments:["ssr"]}, inspectorPort:false, config:{ main:"vinext/server/fetch-handler", compatibility_flags:["nodejs_compat"], d1_databases:hostingConfig.d1?[{binding:hostingConfig.d1,database_name:"site-creator-d1",database_id:PLACEHOLDER_DATABASE_ID}]:[], r2_buckets:hostingConfig.r2?[{binding:hostingConfig.r2,bucket_name:"site-creator-r2"}]:[] } }) as Plugin[]));
  return {
    define: { __PHYGITAL_BUILD_API_URL__: JSON.stringify(apiUrl) },
    optimizeDeps: { exclude: ["next", "next/link", "next/navigation", "lucide-react"] },
    server:{
      host: "127.0.0.1",
      allowedHosts: [".ngrok-free.app", ".ngrok-free.dev", ".ngrok.io", "localhost", "127.0.0.1"],
      proxy: {
        "/api/v1": { target: "http://127.0.0.1:8080", changeOrigin: true },
        "/uploads": { target: "http://127.0.0.1:8080", changeOrigin: true },
      },
    },
    plugins,
  };
});
