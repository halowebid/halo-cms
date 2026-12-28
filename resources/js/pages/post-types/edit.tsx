import type { PostType } from "@/types/content"

import { PostTypeDesigner } from "./designer"

export function EditPostType({ postType }: { postType: PostType }) {
  return (
    <PostTypeDesigner
      key={`${postType.id}-${postType.candidateId}`}
      postType={postType}
    />
  )
}

export { EditPostType as default }
