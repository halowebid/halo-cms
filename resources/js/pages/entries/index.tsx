import { Form, Link } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"
import { PlusIcon, SearchIcon } from "lucide-react"

import type { Entry, PostType } from "@/types/content"

import { Badge } from "@/components/ui/badge"
import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import {
  Table,
  TableCaption,
  TableHeader,
  TableRow,
  TableHead,
  TableCell,
  TableBody,
} from "@/components/ui/table"
import { Text } from "@/components/ui/text"
import { Workspace } from "@/layouts/workspace"
import { tokens } from "@/styles/tokens.stylex"

const statusFilters = [
  { value: "", label: "All" },
  { value: "draft", label: "Drafts" },
  { value: "in_trash", label: "Trash" },
]

export function EntriesIndex({
  postType,
  entries,
  search,
  status = "",
  page,
  hasMore,
}: {
  postType: PostType
  entries: Entry[]
  search: string
  status?: string
  page: number
  hasMore: boolean
}) {
  const base = `/dashboard/content/${postType.id}`

  function listURL(next: { search?: string; status?: string; page?: number }) {
    const params = new URLSearchParams()
    const nextSearch = next.search ?? search
    const nextStatus = next.status ?? status
    const nextPage = next.page ?? 1

    if (nextSearch) params.set("search", nextSearch)

    if (nextStatus) params.set("status", nextStatus)

    if (nextPage > 1) params.set("page", String(nextPage))

    const query = params.toString()

    return query ? `${base}?${query}` : base
  }

  return (
    <Workspace
      title={postType.plural}
      actions={
        <Button render={<Link href={`${base}/create`} />} size="sm">
          <PlusIcon size={16} aria-hidden />
          New {postType.label}
        </Button>
      }
    >
      <Box render={<div {...stylex.props(styles.toolbar)} />}>
        <Box
          render={
            <nav aria-label="Status filter" {...stylex.props(styles.actions)} />
          }
        >
          {statusFilters.map((item) => (
            <Button
              key={item.value || "all"}
              size="sm"
              variant={status === item.value ? "secondary" : "ghost"}
              render={
                <Link
                  href={listURL({ status: item.value, page: 1 })}
                  aria-current={status === item.value ? "page" : undefined}
                  {...stylex.props(styles.button)}
                />
              }
            >
              {item.label}
            </Button>
          ))}
        </Box>
        <Form action={base} method="get">
          {({ processing }) => (
            <Box render={<div {...stylex.props(styles.search)} />}>
              {status && <input type="hidden" name="status" value={status} />}
              <Input
                key={search}
                type="search"
                name="search"
                aria-label={`Search ${postType.plural}`}
                placeholder={`Search ${postType.plural}`}
                defaultValue={search}
              />
              <Button variant="outline" type="submit" disabled={processing}>
                <SearchIcon size={16} aria-hidden />
                Search
              </Button>
            </Box>
          )}
        </Form>
      </Box>
      <Table variant="card" rowBorders>
        <TableCaption>
          {postType.plural} · Page {page}
        </TableCaption>
        <TableHeader>
          <TableRow>
            <TableHead scope="col">Title</TableHead>
            <TableHead scope="col">Status</TableHead>
            <TableHead scope="col">Actions</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {entries.map((entry) => (
            <EntryRow key={entry.id} entry={entry} base={base} />
          ))}
          {entries.length === 0 && (
            <TableRow>
              <TableCell colSpan={3}>
                <Text tone="muted">
                  {search
                    ? "No matches. Try a different search."
                    : "No entries found."}
                </Text>
              </TableCell>
            </TableRow>
          )}
        </TableBody>
      </Table>
      <Box render={<div {...stylex.props(styles.actions)} />}>
        {page > 1 && (
          <Button
            render={<Link href={listURL({ page: page - 1 })} />}
            variant="outline"
          >
            Previous
          </Button>
        )}

        {hasMore && (
          <Button
            render={<Link href={listURL({ page: page + 1 })} />}
            variant="outline"
          >
            Next
          </Button>
        )}
      </Box>
      <Box>
        <Button
          variant="ghost"
          size="sm"
          render={<Link href="/dashboard/post-types" />}
        >
          Post types
        </Button>
      </Box>
    </Workspace>
  )
}

function entryStatus(entry: Entry) {
  if (entry.status === "in_trash") return "Trash"

  if (entry.publicationState === "published") return "Published"

  if (entry.publicationState === "modified") return "Modified"

  return "Draft"
}

export function EntryRow({ entry, base }: { entry: Entry; base: string }) {
  const title = entry.title || "Untitled"
  const href = `${base}/${entry.id}/edit`

  return (
    <TableRow>
      <TableCell>
        <Link href={href} {...stylex.props(styles.title)}>
          {title}
        </Link>
      </TableCell>
      <TableCell>
        <Badge variant="secondary">{entryStatus(entry)}</Badge>
      </TableCell>
      <TableCell>
        <Button
          variant="ghost"
          size="sm"
          render={<Link href={href} aria-label={`Edit ${title}`} />}
        >
          Edit
        </Button>
      </TableCell>
    </TableRow>
  )
}

const styles = stylex.create({
  toolbar: {
    display: "flex",
    alignItems: "center",
    justifyContent: "space-between",
    gap: "0.75rem",
    flexWrap: "wrap",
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
  search: {
    display: "flex",
    alignItems: "center",
    gap: "0.5rem",
    maxInlineSize: "100%",
    inlineSize: "min(23rem,100%)",
  },
  title: {
    color: tokens["--foreground"],
    fontWeight: 600,
    textDecoration: { default: "none", ":hover": "underline" },
  },
})

export { EntriesIndex as default }
