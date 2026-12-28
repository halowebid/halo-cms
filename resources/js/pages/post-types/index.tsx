import { Link } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"

import type { PostType } from "@/types/content"

import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"
import { Workspace } from "@/layouts/workspace"
import { tokens } from "@/styles/tokens.stylex"

export function PostTypesIndex({ types }: { types: PostType[] }) {
  return (
    <Workspace title="Post types">
      <Button
        render={
          <Link
            href="/dashboard/post-types/create"
            {...stylex.props(styles.button)}
          />
        }
      >
        New post type
      </Button>
      {types.length === 0 ? (
        <Text>No post types yet. Create one to start.</Text>
      ) : (
        <Stack>
          {types.map((type) => (
            <Box key={type.id} render={<div {...stylex.props(styles.row)} />}>
              <Text variant="label">
                {type.plural} · {type.activeId ? "Active" : "Not active"}
                {type.candidateId !== type.activeId ? " · Changes pending" : ""}
              </Text>
              <Box render={<div {...stylex.props(styles.actions)} />}>
                <Button
                  render={
                    <Link
                      href={`/dashboard/post-types/${type.id}/edit`}
                      {...stylex.props(styles.button)}
                    />
                  }
                  variant="outline"
                >
                  Edit {type.label}
                </Button>
                {type.activeId && (
                  <Button
                    render={
                      <Link
                        href={`/dashboard/content/${type.id}`}
                        {...stylex.props(styles.button)}
                      />
                    }
                    variant="outline"
                  >
                    Open {type.plural}
                  </Button>
                )}
                <Button
                  render={
                    <Link
                      href={`/dashboard/post-types/create?duplicate=${type.id}`}
                      {...stylex.props(styles.button)}
                    />
                  }
                  variant="outline"
                >
                  Duplicate
                </Button>
                <Button
                  render={
                    <a
                      href={`/dashboard/post-types/${type.id}/export`}
                      download
                      {...stylex.props(styles.button)}
                    />
                  }
                  variant="outline"
                >
                  Export JSON
                </Button>
              </Box>
            </Box>
          ))}
        </Stack>
      )}
    </Workspace>
  )
}

const styles = stylex.create({
  row: {
    display: "flex",
    flexDirection: "column",
    gap: `calc(${tokens["--spacing"]} * 4)`,
    padding: `calc(${tokens["--spacing"]} * 4)`,
    borderWidth: 1,
    borderStyle: "solid",
    borderColor: tokens["--border"],
    borderRadius: tokens["--radius"],
    minInlineSize: 0,
  },
  actions: {
    display: "flex",
    flexWrap: "wrap",
    gap: `calc(${tokens["--spacing"]} * 2)`,
  },
  button: {
    alignSelf: "flex-start",
    maxInlineSize: "100%",
    blockSize: "auto",
    minBlockSize: "2.5rem",
    whiteSpace: "normal",
    overflowWrap: "anywhere",
    textAlign: "center",
  },
})

export { PostTypesIndex as default }
