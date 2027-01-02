import { defineNavbarConfig } from "vuepress-theme-plume";

export const navbar = defineNavbarConfig([
  { text: "Home", link: "/", icon: "mdi:home" },

  {
    text: "Getting Started",
    icon: "mdi:rocket-launch",
    items: [
      { text: "Overview", link: "/getting-started/overview", icon: "mdi:eye" },
      {
        text: "Installation",
        link: "/getting-started/installation",
        icon: "mdi:download",
      },
      {
        text: "Quick start",
        link: "/getting-started/quick",
        icon: "mdi:flash",
      },
    ],
  },

  {
    text: "Guides",
    icon: "mdi:compass",
    items: [
      {
        text: "Connect",
        items: [
          { text: "Log in", link: "/guides/login", icon: "mdi:login" },
          { text: "Contexts", link: "/guides/contexts", icon: "mdi:layers" },
          {
            text: "Try the demo controller",
            link: "/guides/demo",
            icon: "mdi:test-tube",
          },
        ],
      },
      {
        text: "Operate the network",
        items: [
          { text: "Clients", link: "/guides/clients", icon: "mdi:devices" },
          {
            text: "Devices",
            link: "/guides/devices",
            icon: "mdi:access-point",
          },
          { text: "Switch ports", link: "/guides/ports", icon: "mdi:ethernet" },
          { text: "Settings", link: "/guides/settings", icon: "mdi:tune" },
          {
            text: "Configuration as code",
            link: "/guides/apply",
            icon: "mdi:file-check",
          },
          {
            text: "Roll out with Buckle",
            link: "/guides/buckle",
            icon: "mdi:source-branch-sync",
          },
        ],
      },
      {
        text: "See the network",
        items: [
          {
            text: "Dashboard",
            link: "/guides/dashboard",
            icon: "mdi:view-dashboard",
          },
          { text: "Topology", link: "/guides/topology", icon: "mdi:graph" },
          {
            text: "Events and logs",
            link: "/guides/events",
            icon: "mdi:text-box-search",
          },
        ],
      },
      {
        text: "Make it yours",
        items: [
          {
            text: "Configuration file",
            link: "/guides/configuration",
            icon: "mdi:file-cog",
          },
          { text: "Themes", link: "/guides/themes", icon: "mdi:palette" },
          {
            text: "Interactive shell",
            link: "/guides/shell",
            icon: "mdi:console",
          },
          {
            text: "Prompt integration",
            link: "/guides/prompt",
            icon: "mdi:console-line",
          },
        ],
      },
      {
        text: "Automate and debug",
        items: [
          {
            text: "AI agents",
            link: "/guides/agents",
            icon: "mdi:robot-happy",
          },
          {
            text: "Troubleshooting",
            link: "/guides/troubleshooting",
            icon: "mdi:lifebuoy",
          },
        ],
      },
    ],
  },

  {
    text: "Understanding",
    icon: "mdi:lightbulb",
    items: [
      {
        text: "Architecture",
        link: "/understanding/architecture",
        icon: "mdi:toy-brick",
      },
      {
        text: "API coverage",
        link: "/understanding/api-coverage",
        icon: "mdi:api",
      },
      {
        text: "Security",
        link: "/understanding/security",
        icon: "mdi:shield-lock",
      },
    ],
  },

  {
    text: "Reference",
    icon: "mdi:book",
    items: [
      { text: "CLI", link: "/reference/cli/", icon: "mdi:terminal" },
      {
        text: "Output and exit codes",
        link: "/reference/exit-codes-and-output",
        icon: "mdi:code-json",
      },
      {
        text: "Environment variables",
        link: "/reference/environment",
        icon: "mdi:variable",
      },
      {
        text: "Configuration file",
        link: "/reference/configuration",
        icon: "mdi:file-cog",
      },
      { text: "Theme files", link: "/reference/themes", icon: "mdi:palette" },
      {
        text: "Dashboard widgets",
        link: "/reference/widgets",
        icon: "mdi:view-dashboard-variant",
      },
      {
        text: "Manifests",
        link: "/reference/manifests",
        icon: "mdi:file-document-multiple",
      },
      { text: "Filter language", link: "/reference/filters", icon: "mdi:filter" },
    ],
  },

  {
    text: "More",
    icon: "mdi:dots-horizontal",
    items: [
      {
        text: "Download",
        link: "https://github.com/spechtlabs/unifi-cli/releases",
        target: "_blank",
        rel: "noopener noreferrer",
        icon: "mdi:download",
      },
      {
        text: "Report an Issue",
        link: "https://github.com/spechtlabs/unifi-cli/issues/new/choose",
        target: "_blank",
        rel: "noopener noreferrer",
        icon: "mdi:bug-outline",
      },
    ],
  },
]);
