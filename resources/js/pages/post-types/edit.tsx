import type { PostType } from "@/types/content"

import { PostTypeDesigner } from "./designer"

export function EditPostType({
  postType,
  activePostType,
}: {
  postType: PostType
  activePostType?: PostType
}) {
  return (
    <PostTypeDesigner
      key={`${postType.id}-${postType.candidateId}`}
      postType={postType}
      activePostType={activePostType}
    />
  )
}

export { EditPostType as default }
