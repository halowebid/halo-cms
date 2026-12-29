import * as stylex from "@stylexjs/stylex"

import { themeMarker, tokens } from "@/styles/tokens.stylex"

export const styles = stylex.create({
  pageHeader: {
    display: "flex",
    alignItems: "center",
    flexWrap: "wrap",
    gap: "0.875rem",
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
      default: tokens["--radius-lg"],
      "@media (max-width: 720px)": 0,
    },
  },
  toolbar: {
    display: "flex",
    justifyContent: "space-between",
    gap: `calc(${tokens["--spacing"]} * 3)`,
    alignItems: "center",
    minBlockSize: "3.5rem",
    borderBlockEnd: `1px solid ${tokens["--sidebar-border"]}`,
    maxInlineSize: "80rem",
    paddingInline: {
      default: `calc(${tokens["--spacing"]} * 8)`,
      "@media (max-width: 720px)": `calc(${tokens["--spacing"]} * 4)`,
    },
  },
  location: {
    display: "flex",
    alignItems: "center",
    gap: `calc(${tokens["--spacing"]} * 2)`,
    minWidth: 0,
    color: tokens["--muted-foreground"],
    fontSize: "0.875rem",
  },
  current: {
    color: tokens["--foreground"],
    fontWeight: 500,
    overflow: "hidden",
    whiteSpace: "nowrap",
    textOverflow: "ellipsis",
    minWidth: 0,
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
    padding: {
      default: `calc(${tokens["--spacing"]} * 8)`,
      "@media (max-width: 720px)": `calc(${tokens["--spacing"]} * 4)`,
    },
    overflowWrap: "anywhere",
  },
  name: {
    overflow: "hidden",
    textOverflow: "ellipsis",
    whiteSpace: "nowrap",
    maxInlineSize: "30vw",
  },
  empty: {
    color: tokens["--muted-foreground"],
    fontSize: "0.8125rem",
    padding: `calc(${tokens["--spacing"]} * 2)`,
  },
})
