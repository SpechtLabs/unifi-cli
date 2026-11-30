import { defineThemeConfig } from "vuepress-theme-plume";
import { navbar } from "./navbar";

/**
 * @see https://theme-plume.vuejs.press/config/basic/
 */
export default defineThemeConfig({
  logo: "/images/specht.png",

  appearance: true, // Dark mode

  social: [
    {
      icon: "github",
      link: "https://github.com/spechtlabs/unifi-cli",
    },
  ],
  navbarSocialInclude: ["github"],
  aside: true,

  prevPage: true,
  nextPage: true,
  createTime: true,

  footer: {
    message:
      '<a target="_self" href="https://specht-labs.de/impressum/">Impressum</a> - <a target="_self" href="https://specht-labs.de/datenschutz/">Datenschutz</a> - Powered by <a target="_blank" href="https://v2.vuepress.vuejs.org/">VuePress</a>',
    copyright:
      '&#169; 2026 Cedric Specht - <a target="_self" href="https://specht-labs.de/">Specht Labs</a>',
  },

  profile: {
    avatar: "/images/specht-labs-rounded.png",
    name: "Specht Labs",
    description:
      "Specht Labs builds open-source tools for people who run infrastructure.",
    location: "Hamburg, Germany",
  },

  navbar,
});
