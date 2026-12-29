import * as stylex from "@stylexjs/stylex"

import { themeMarker, tokens } from "@/styles/tokens.stylex"

export const styles = stylex.create({
  pageHeader: {
    display: "flex",
    alignItems: "center",
    flexWrap: "wrap",
    gap: "0.875rem",
    justifyContent: "space-between",
  },
  heading: {
    fontSize: { ":is(h1)": "1.5rem" },
    fontWeight: 500,
  },
  shell: {
    minHeight: "100dvh",
    display: "grid",
    backgroundColor: {
      default: tokens["--muted"],
      [stylex.when.ancestor('[data-theme="dark"]', themeMarker)]:
        tokens["--background"],
    },
    padding: {
      default: `calc(${tokens["--spacing"]} * 2)`,
      "@media (max-width: 720px)": 0,
    },
    gridTemplateColumns: {
      default: "14.5rem minmax(0, 1fr)",
      "@media (max-width: 720px)": "minmax(0, 1fr)",
    },
  },
  collapsed: {
    gridTemplateColumns: "minmax(0, 1fr)",
  },
  main: {
    minWidth: 0,
    backgroundColor: tokens["--card"],
    border: {
      default: `1px solid ${tokens["--border"]}`,
      "@media (max-width: 720px)": 0,
    },
    borderRadius: {
      default: "1rem",
      "@media (max-width: 720px)": 0,
    },
  },
  toolbar: {
    display: "flex",
    justifyContent: "space-between",
    gap: `calc(${tokens["--spacing"]} * 3)`,
    alignItems: "center",
    minBlockSize: "3.5rem",

    paddingInline: {
      default: `calc(${tokens["--spacing"]} * 8)`,
      "@media (max-width: 720px)": `calc(${tokens["--spacing"]} * 4)`,
    },
  },
  location: {
    display: "flex",
    alignItems: "center",
  },
  navigation: {
    display: "flex",
    flexDirection: "column",
    blockSize: "100%",
    minBlockSize: 0,
  },
  account: {
    display: "flex",
    alignItems: "center",
    padding: `calc(${tokens["--spacing"]} * 3)`,
    borderBlockStart: `1px solid ${tokens["--sidebar-border"]}`,
  },
  accountLabel: {
    color: tokens["--muted-foreground"],
    fontSize: "0.875rem",
  },
  navLink: {
    justifyContent: "flex-start",
    color: tokens["--muted-foreground"],
    fontSize: "0.875rem",
    fontWeight: 400,
    minBlockSize: "2rem",
  },
  navLinkActive: {
    backgroundColor: tokens["--accent"],
    color: tokens["--foreground"],
    fontWeight: 500,
  },
  content: {
    padding: `calc(${tokens["--spacing"]} * 3)`,
  },
  brand: {
    display: "flex",
    alignItems: "center",
    gap: `calc(${tokens["--spacing"]} * 2)`,
  },
  brandName: {
    display: "block",
    fontSize: "0.875rem",
    letterSpacing: "-0.02em",
    fontWeight: 500,
    lineHeight: "1.2",
  },
  topActions: {
    display: "grid",
    gap: tokens["--spacing"],
    marginBlock: `calc(${tokens["--spacing"]} * 4)`,
  },
  itemName: {
    flex: "1",
    overflow: "hidden",
    textOverflow: "ellipsis",
    whiteSpace: "nowrap",
  },
  items: {
    display: "grid",
    gap: "2px",
  },
  section: {
    marginBlockStart: `calc(${tokens["--spacing"]} * 4)`,
  },
  sectionHeader: {
    minHeight: "31px",
    paddingLeft: "9px",
    display: "flex",
    alignItems: "center",
    justifyContent: "space-between",
    color: tokens["--muted-foreground"],
    fontSize: 14,
    lineHeight: 1.5,
  },
  sidebar: {
    position: "sticky",
    top: `calc(${tokens["--spacing"]} * 2)`,
    blockSize: `calc(100dvh - ${tokens["--spacing"]} * 4)`,
    display: "flex",
    flexDirection: "column",
  },
  drawer: { inlineSize: "min(280px,90vw)" },
  body: {
    maxInlineSize: "80rem",
    marginInline: "auto",
    padding: {
      default: `calc(${tokens["--spacing"]} * 8)`,
      "@media (max-width: 720px)": `calc(${tokens["--spacing"]} * 4)`,
    },
    overflowWrap: "anywhere",
  },
  narrow: {
    maxInlineSize: "48rem",
  },
  empty: {
    color: tokens["--muted-foreground"],
    fontSize: "0.8125rem",
    padding: `calc(${tokens["--spacing"]} * 2)`,
  },
})
