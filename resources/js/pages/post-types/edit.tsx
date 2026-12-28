import type { PostType, TypeOption } from "@/types/content"

import { PostTypeDesigner } from "./designer"

export function EditPostType({
  postType,
  activePostType,
  availableTypes,
}: {
  postType: PostType
  activePostType?: PostType
  availableTypes?: TypeOption[]
}) {
  return (
    <PostTypeDesigner
      key={`${postType.id}-${postType.candidateId}`}
      postType={postType}
      activePostType={activePostType}
      availableTypes={availableTypes}
    />
  )
}

export { EditPostType as default }
