import { Link } from "@inertiajs/react"

import type { PostType } from "@/types/content"

import { ContentPage } from "@/components/content-page"
import { Button } from "@/components/ui/button"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"

export function PostTypesIndex({ types }: { types: PostType[] }) {
  return (
    <ContentPage title="Post types">
      <Button render={<Link href="/dashboard/post-types/create" />}>
        New post type
      </Button>
      {types.length === 0 ? (
        <Text>No post types yet. Create one to start.</Text>
      ) : (
        <Stack>
          {types.map((type) => (
            <Stack key={type.id}>
              <Text>
                {type.plural} · {type.activeId ? "Active" : "Not active"}
                {type.candidateId !== type.activeId ? " · Changes pending" : ""}
              </Text>
              <Button
                render={<Link href={`/dashboard/post-types/${type.id}/edit`} />}
                variant="outline"
              >
                Edit {type.label}
              </Button>
              {type.activeId && (
                <Button
                  render={<Link href={`/dashboard/content/${type.id}`} />}
                  variant="outline"
                >
                  Open {type.plural}
                </Button>
              )}
            </Stack>
          ))}
        </Stack>
      )}
    </ContentPage>
  )
}

export { PostTypesIndex as default }
