import type {
  CustomFieldRegistration,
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
  customFields,
  migrationPreview,
}: {
  postType: PostType
  activePostType?: PostType
  availableTypes?: TypeOption[]
  roles?: RoleSummary[]
  customFields?: CustomFieldRegistration[]
  migrationPreview?: MigrationReport
}) {
  return (
    <PostTypeDesigner
      key={`${postType.id}-${postType.candidateId}`}
      postType={postType}
      activePostType={activePostType}
      availableTypes={availableTypes}
      roles={roles}
      customFields={customFields}
      migrationPreview={migrationPreview}
    />
  )
}

export { EditPostType as default }
