import type {
  MigrationReport,
  PostType,
  RoleSummary,
  TypeOption,
} from "@/types/content"

import { PostTypeDesigner } from "./designer"

export function EditPostType({
  postType,
  activePostType,
  availableTypes,
  roles,
  migrationPreview,
}: {
  postType: PostType
  activePostType?: PostType
  availableTypes?: TypeOption[]
  roles?: RoleSummary[]
  migrationPreview?: MigrationReport
}) {
  return (
    <PostTypeDesigner
      key={`${postType.id}-${postType.candidateId}`}
      postType={postType}
      activePostType={activePostType}
      availableTypes={availableTypes}
      roles={roles}
      migrationPreview={migrationPreview}
    />
  )
}

export { EditPostType as default }
