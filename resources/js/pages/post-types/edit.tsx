import type { MigrationReport, PostType, TypeOption } from "@/types/content"

import { PostTypeDesigner } from "./designer"

export function EditPostType({
  postType,
  activePostType,
  availableTypes,
  migrationPreview,
}: {
  postType: PostType
  activePostType?: PostType
  availableTypes?: TypeOption[]
  migrationPreview?: MigrationReport
}) {
  return (
    <PostTypeDesigner
      key={`${postType.id}-${postType.candidateId}`}
      postType={postType}
      activePostType={activePostType}
      availableTypes={availableTypes}
      migrationPreview={migrationPreview}
    />
  )
}

export { EditPostType as default }
