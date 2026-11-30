import { viteBundler } from "@vuepress/bundler-vite";
import { registerComponentsPlugin } from "@vuepress/plugin-register-components";
import { path } from "@vuepress/utils";
import container from "markdown-it-container";
import { defineUserConfig } from "vuepress";
import { plumeTheme } from "vuepress-theme-plume";

export default defineUserConfig({
  base: "/",
  lang: "en-US",
  title: "unifi-cli",
  description:
    "Your whole UniFi network from the terminal.",

  head: [
    [
      "meta",
      {
        name: "description",
        content:
          "unifi-cli manages UniFi Network from the terminal: clients, devices, switch ports, networks, WiFi and firewall settings, a live dashboard, and declarative manifests, for humans and for agents.",
      },
    ],
    ["link", { rel: "icon", type: "image/png", href: "/images/specht.png" }],
  ],

  bundler: viteBundler(),
  shouldPrefetch: false,

  pagePatterns: ["**/*.md", "!.vuepress", "!node_modules"],

  extendsMarkdown: (md) => {
    md.use(container, "terminal", {
      validate: (params: string) => {
        const info = params.trim();
        return /^terminal(?:\s+.*)?$/.test(info);
      },
      render: (tokens: any[], idx: number) => {
        const token = tokens[idx];
        if (token.nesting === 1) {
          const info = token.info.trim();
          const rest = info.replace(/^terminal\s*/, "");
          const attrs: Record<string, string> = {};
          const attrRegex = /(\w+)=((?:\"[^\"]*\")|(?:'[^']*')|(?:[^\s]+))/g;
          let consumed = "";
          let m: RegExpExecArray | null;
          while ((m = attrRegex.exec(rest)) !== null) {
            const key = m[1];
            let val = m[2];
            if (
              (val.startsWith('"') && val.endsWith('"')) ||
              (val.startsWith("'") && val.endsWith("'"))
            ) {
              val = val.slice(1, -1);
            }
            attrs[key] = val;
            consumed += m[0] + " ";
          }
          const positional = rest.replace(consumed, "").trim();
          const titleRaw = attrs.title ?? positional ?? "";
          const title = titleRaw ? md.utils.escapeHtml(titleRaw) : "";
          const titleAttr = title ? ` title=\"${title}\"` : "";
          return `\n<Terminal${titleAttr}>\n`;
        }
        return `\n</Terminal>\n`;
      },
    });

    md.use(container, "cast", {
      validate: (params: string) => {
        const info = params.trim();
        return /^cast(?:\s+.*)?$/.test(info);
      },
      render: (tokens: any[], idx: number) => {
        const token = tokens[idx];
        if (token.nesting === 1) {
          const info = token.info.trim();
          const rest = info.replace(/^cast\s*/, "");
          const attrs: Record<string, string> = {};
          const attrRegex = /(\w+)=((?:\"[^\"]*\")|(?:'[^']*')|(?:[^\s]+))/g;
          let m: RegExpExecArray | null;
          while ((m = attrRegex.exec(rest)) !== null) {
            const key = m[1];
            let val = m[2];
            if (
              (val.startsWith('"') && val.endsWith('"')) ||
              (val.startsWith("'") && val.endsWith("'"))
            ) {
              val = val.slice(1, -1);
            }
            attrs[key] = val;
          }

          const src = attrs.src ? md.utils.escapeHtml(attrs.src) : "";
          const title = attrs.title ? md.utils.escapeHtml(attrs.title) : "";
          const rows = attrs.rows ? Number.parseInt(attrs.rows, 10) : 16;
          const rowsAttr = Number.isFinite(rows) ? ` :rows="${rows}"` : "";
          const titleAttr = title ? ` title="${title}"` : "";
          return `\n<AsciinemaCast src="${src}"${titleAttr}${rowsAttr} />\n`;
        }
        return "\n";
      },
    });
  },

  plugins: [
    registerComponentsPlugin({
      componentsDir: path.resolve(__dirname, "./components"),
    }),
  ],

  theme: plumeTheme({
    docsRepo: "https://github.com/spechtlabs/unifi-cli",
    docsDir: "docs",
    docsBranch: "main",

    editLink: true,
    lastUpdated: false,
    contributors: false,

    cache: "filesystem",
    search: { provider: "local" },

    sidebar: {
      "/getting-started/": [
        {
          text: "Getting Started",
          icon: "mdi:rocket-launch",
          prefix: "/getting-started/",
          items: [
            { text: "Overview", link: "overview", icon: "mdi:eye" },
            {
              text: "Installation",
              link: "installation",
              icon: "mdi:download",
            },
            {
              text: "Quick start",
              link: "quick",
              icon: "mdi:flash",
              badge: "5 min",
            },
          ],
        },
      ],

      "/guides/": [
        {
          text: "How-to Guides",
          icon: "mdi:compass",
          prefix: "/guides/",
          items: [
            {
              text: "Connect",
              icon: "mdi:lan-connect",
              link: "login",
              items: [
                { text: "Log in", link: "login", icon: "mdi:login" },
                { text: "Contexts", link: "contexts", icon: "mdi:layers" },
                {
                  text: "Try the demo controller",
                  link: "demo",
                  icon: "mdi:test-tube",
                },
              ],
            },
            {
              text: "Operate the network",
              icon: "mdi:router-network",
              link: "clients",
              items: [
                { text: "Clients", link: "clients", icon: "mdi:devices" },
                {
                  text: "Devices",
                  link: "devices",
                  icon: "mdi:access-point",
                },
                { text: "Switch ports", link: "ports", icon: "mdi:ethernet" },
                { text: "Settings", link: "settings", icon: "mdi:tune" },
                {
                  text: "Configuration as code",
                  link: "apply",
                  icon: "mdi:file-check",
                },
                {
                  text: "Administrators",
                  link: "users",
                  icon: "mdi:account-key",
                },
              ],
            },
            {
              text: "See the network",
              icon: "mdi:monitor-dashboard",
              link: "dashboard",
              items: [
                {
                  text: "Dashboard",
                  link: "dashboard",
                  icon: "mdi:view-dashboard",
                },
                { text: "Topology", link: "topology", icon: "mdi:graph" },
                {
                  text: "Events and logs",
                  link: "events",
                  icon: "mdi:text-box-search",
                },
              ],
            },
            {
              text: "Make it yours",
              icon: "mdi:cog",
              link: "configuration",
              items: [
                {
                  text: "Configuration file",
                  link: "configuration",
                  icon: "mdi:file-cog",
                },
                { text: "Themes", link: "themes", icon: "mdi:palette" },
                {
                  text: "Interactive shell",
                  link: "shell",
                  icon: "mdi:console",
                },
                {
                  text: "Prompt integration",
                  link: "prompt",
                  icon: "mdi:console-line",
                },
                {
                  text: "Tab completion",
                  link: "completion",
                  icon: "mdi:keyboard",
                },
              ],
            },
            {
              text: "Automate and debug",
              icon: "mdi:robot",
              link: "agents",
              items: [
                {
                  text: "AI agents",
                  link: "agents",
                  icon: "mdi:robot-happy",
                },
                {
                  text: "Troubleshooting",
                  link: "troubleshooting",
                  icon: "mdi:lifebuoy",
                },
              ],
            },
          ],
        },
      ],

      "/understanding/": [
        {
          text: "Understanding unifi-cli",
          icon: "mdi:lightbulb",
          collapsed: false,
          prefix: "/understanding/",
          items: [
            {
              text: "Architecture",
              link: "architecture",
              icon: "mdi:toy-brick",
            },
            {
              text: "API coverage",
              link: "api-coverage",
              icon: "mdi:api",
            },
            {
              text: "Security",
              link: "security",
              icon: "mdi:shield-lock",
            },
          ],
        },
      ],

      "/reference/": [
        {
          text: "Reference",
          icon: "mdi:book",
          collapsed: false,
          prefix: "/reference/",
          items: [
            {
              text: "CLI",
              icon: "mdi:terminal",
              link: "cli/",
              prefix: "cli/",
              collapsed: true,
              items: [
                { text: "All commands", link: "" },
                {
                  text: "Network",
                  collapsed: true,
                  prefix: "",
                  items: [
                    { text: "unifi clients", link: "clients" },
                    { text: "unifi consoles", link: "consoles" },
                    { text: "unifi devices", link: "devices" },
                    { text: "unifi ports", link: "ports" },
                    { text: "unifi sites", link: "sites" },
                  ],
                },
                {
                  text: "Monitoring",
                  collapsed: true,
                  prefix: "",
                  items: [
                    { text: "unifi dashboard", link: "dashboard" },
                    { text: "unifi events", link: "events" },
                    { text: "unifi topology", link: "topology" },
                  ],
                },
                {
                  text: "Settings",
                  collapsed: true,
                  prefix: "",
                  items: [
                    { text: "unifi acls", link: "acls" },
                    { text: "unifi ddns", link: "ddns" },
                    { text: "unifi dns", link: "dns" },
                    { text: "unifi firewall", link: "firewall" },
                    { text: "unifi internet", link: "internet" },
                    { text: "unifi known-clients", link: "known-clients" },
                    { text: "unifi networks", link: "networks" },
                    { text: "unifi port-forwards", link: "port-forwards" },
                    { text: "unifi port-profiles", link: "port-profiles" },
                    { text: "unifi radius", link: "radius" },
                    { text: "unifi routes", link: "routes" },
                    { text: "unifi settings", link: "settings" },
                    { text: "unifi traffic", link: "traffic" },
                    { text: "unifi users", link: "users" },
                    { text: "unifi vouchers", link: "vouchers" },
                    { text: "unifi vpn", link: "vpn" },
                    { text: "unifi wifi", link: "wifi" },
                  ],
                },
                {
                  text: "Configuration as code",
                  collapsed: true,
                  prefix: "",
                  items: [
                    { text: "unifi apply", link: "apply" },
                    { text: "unifi diff", link: "diff" },
                    { text: "unifi export", link: "export" },
                    { text: "unifi resources", link: "resources" },
                  ],
                },
                {
                  text: "Contexts and CLI",
                  collapsed: true,
                  prefix: "",
                  items: [
                    { text: "unifi completion", link: "completion" },
                    { text: "unifi config", link: "config" },
                    { text: "unifi ctx", link: "ctx" },
                    { text: "unifi login", link: "login" },
                    { text: "unifi logout", link: "logout" },
                    { text: "unifi prompt", link: "prompt" },
                    { text: "unifi shell", link: "shell" },
                    { text: "unifi theme", link: "theme" },
                    { text: "unifi version", link: "version" },
                  ],
                },
              ],
            },
            {
              text: "Output and exit codes",
              link: "exit-codes-and-output",
              icon: "mdi:code-json",
            },
            {
              text: "Environment variables",
              link: "environment",
              icon: "mdi:variable",
            },
            {
              text: "Configuration file",
              link: "configuration",
              icon: "mdi:file-cog",
            },
            { text: "Theme files", link: "themes", icon: "mdi:palette" },
            {
              text: "Dashboard widgets",
              link: "widgets",
              icon: "mdi:view-dashboard-variant",
            },
            {
              text: "Manifests",
              link: "manifests",
              icon: "mdi:file-document-multiple",
            },
            { text: "Filter language", link: "filters", icon: "mdi:filter" },
          ],
        },
      ],
    },

    markdown: {
      collapse: true,
      timeline: true,
      plot: true,
      mermaid: true,
      image: {
        figure: true,
        lazyload: true,
        mark: true,
        size: true,
      },
    },

    watermark: false,
  }),
});
