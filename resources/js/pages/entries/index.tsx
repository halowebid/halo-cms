import { Form, Link } from "@inertiajs/react"

import type { Entry, PostType } from "@/types/content"

import { ContentPage } from "@/components/content-page"
import { InstallationField } from "@/components/installation-layout"
import { Button } from "@/components/ui/button"
import { HStack } from "@/components/ui/hstack"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"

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
    <ContentPage title={postType.plural}>
      <HStack>
        <Button
          render={<Link href="/dashboard/post-types" />}
          variant="outline"
        >
          Post types
        </Button>
        <Button render={<Link href={`${base}/create`} />}>
          New {postType.label}
        </Button>
      </HStack>
      <Form action={base} method="get">
        {({ processing }) => (
          <Stack>
            <InstallationField
              name="search"
              label="Search"
              defaultValue={search}
            />
            <Button type="submit" disabled={processing}>
              Search
            </Button>
          </Stack>
        )}
      </Form>
      {entries.length === 0 ? (
        <Text>No entries found.</Text>
      ) : (
        <Stack>
          {entries.map((entry) => (
            <HStack key={entry.id}>
              <Button
                render={<Link href={`${base}/${entry.id}/edit`} />}
                variant="outline"
              >
                {entry.title || "Untitled"}
              </Button>
              <Text>{entry.status === "in_trash" ? "Trash" : "Draft"}</Text>
            </HStack>
          ))}
        </Stack>
      )}
      <HStack>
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
      </HStack>
    </ContentPage>
  )
}

export { EntriesIndex as default }
