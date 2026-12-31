import { Link } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"
import { PlusIcon } from "lucide-react"

import type { PostType } from "@/types/content"

import { AISchemaAssistantPanel } from "@/components/ai-schema-assistant"
import { Badge } from "@/components/ui/badge"
import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Text } from "@/components/ui/text"
import { Workspace } from "@/layouts/workspace"
import { tokens } from "@/styles/tokens.stylex"

export function PostTypesIndex({ types }: { types: PostType[] }) {
  return (
    <Workspace title="Post types">
      <Box render={<div {...stylex.props(styles.toolbar)} />}>
        <Button render={<Link href="/dashboard/post-types/create" />} size="sm">
          <PlusIcon size={16} aria-hidden />
          New post type
        </Button>
      </Box>
      <AISchemaAssistantPanel />
      {types.length === 0 ? (
        <Text>No post types yet. Create one to start.</Text>
      ) : (
        <Box
          render={<ul aria-label="Post types" {...stylex.props(styles.list)} />}
        >
          {types.map((type) => (
            <Box key={type.id} render={<li {...stylex.props(styles.row)} />}>
              <Link
                href={`/dashboard/post-types/${type.id}/edit`}
                {...stylex.props(styles.title)}
              >
                {type.plural}
              </Link>
              <Box render={<div {...stylex.props(styles.actions)} />}>
                <Badge variant="secondary">
                  {type.activeId ? "Active" : "Not active"}
                </Badge>
                {type.candidateId !== type.activeId && (
                  <Badge variant="secondary">Changes pending</Badge>
                )}
                <Button
                  size="sm"
                  variant="ghost"
                  render={
                    <Link href={`/dashboard/post-types/${type.id}/edit`} />
                  }
                >
                  Edit {type.label}
                </Button>
                {type.activeId && (
                  <Button
                    size="sm"
                    variant="ghost"
                    render={<Link href={`/dashboard/content/${type.id}`} />}
                  >
                    Open {type.plural}
                  </Button>
                )}
                <Button
                  size="sm"
                  variant="ghost"
                  render={
                    <Link
                      href={`/dashboard/post-types/create?duplicate=${type.id}`}
                    />
                  }
                >
                  Duplicate
                </Button>
                <Button
                  size="sm"
                  variant="ghost"
                  render={
                    <a
                      href={`/dashboard/post-types/${type.id}/export`}
                      aria-label={`Export ${type.label} as JSON`}
                      download
                    />
                  }
                >
                  Export JSON
                </Button>
              </Box>
            </Box>
          ))}
        </Box>
      )}
    </Workspace>
  )
}

const styles = stylex.create({
  toolbar: {
    display: "flex",
    justifyContent: "flex-end",
  },
  list: {
    listStyle: "none",
    padding: 0,
    margin: 0,
    borderWidth: 1,
    borderStyle: "solid",
    borderColor: tokens["--border"],
    borderRadius: tokens["--radius"],
    backgroundColor: tokens["--card"],
  },
  row: {
    display: "flex",
    alignItems: "center",
    justifyContent: "space-between",
    flexWrap: "wrap",
    gap: "0.5rem",
    paddingBlock: "0.5rem",
    paddingInline: "1rem",
    borderBlockEnd: {
      default: `1px solid ${tokens["--border"]}`,
      ":last-child": 0,
    },
    minInlineSize: 0,
  },
  title: {
    color: tokens["--foreground"],
    fontWeight: 500,
    overflowWrap: "anywhere",
    textDecoration: { default: "none", ":hover": "underline" },
  },
  actions: {
    display: "flex",
    alignItems: "center",
    flexWrap: "wrap",
    gap: "0.5rem",
    marginInlineStart: "auto",
  },
})

export { PostTypesIndex as default }
