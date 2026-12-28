import { Form, Link } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"

import type { Entry, PostType } from "@/types/content"

import { InstallationField } from "@/components/installation-layout"
import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"
import { Workspace } from "@/layouts/workspace"
import { tokens } from "@/styles/tokens.stylex"

export function EntriesIndex({
  postType,
  entries,
  search,
  page,
  hasMore,
}: {
  postType: PostType
  entries: Entry[]
  search: string
  page: number
  hasMore: boolean
}) {
  const base = `/dashboard/content/${postType.id}`

  function pageURL(number: number) {
    return `${base}?${new URLSearchParams({ search, page: String(number) })}`
  }

  return (
    <Workspace title={postType.plural}>
      <Box render={<div {...stylex.props(styles.actions)} />}>
        <Button
          render={
            <Link
              href="/dashboard/post-types"
              {...stylex.props(styles.button)}
            />
          }
          variant="outline"
        >
          Post types
        </Button>
        <Button
          render={
            <Link href={`${base}/create`} {...stylex.props(styles.button)} />
          }
        >
          New {postType.label}
        </Button>
      </Box>
      <Form action={base} method="get">
        {({ processing }) => (
          <Box render={<div {...stylex.props(styles.search)} />}>
            <InstallationField
              name="search"
              label="Search"
              defaultValue={search}
            />
            <Button
              type="submit"
              disabled={processing}
              render={<button {...stylex.props(styles.button)} />}
            >
              Search
            </Button>
          </Box>
        )}
      </Form>
      {entries.length === 0 ? (
        <Text>No entries found.</Text>
      ) : (
        <Stack>
          {entries.map((entry) => (
            <Box key={entry.id} render={<div {...stylex.props(styles.row)} />}>
              <Button
                render={
                  <Link
                    href={`${base}/${entry.id}/edit`}
                    {...stylex.props(styles.button)}
                  />
                }
                variant="outline"
              >
                {entry.title || "Untitled"}
              </Button>
              <Text tone="muted" size="small">
                {entry.status === "in_trash" ? "Trash" : "Draft"}
              </Text>
            </Box>
          ))}
        </Stack>
      )}
      <Box render={<div {...stylex.props(styles.actions)} />}>
        {page > 1 && (
          <Button render={<Link href={pageURL(page - 1)} />} variant="outline">
            Previous
          </Button>
        )}
        <Text>Page {page}</Text>
        {hasMore && (
          <Button render={<Link href={pageURL(page + 1)} />} variant="outline">
            Next
          </Button>
        )}
      </Box>
    </Workspace>
  )
}

const styles = stylex.create({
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
  search: {
    display: "flex",
    flexDirection: "column",
    gap: `calc(${tokens["--spacing"]} * 4)`,
    maxInlineSize: "28rem",
  },
  row: {
    display: "flex",
    flexWrap: "wrap",
    justifyContent: "space-between",
    gap: `calc(${tokens["--spacing"]} * 2)`,
    padding: `calc(${tokens["--spacing"]} * 4)`,
    borderWidth: 1,
    borderStyle: "solid",
    borderColor: tokens["--border"],
    borderRadius: tokens["--radius"],
    minInlineSize: 0,
  },
})

export { EntriesIndex as default }
