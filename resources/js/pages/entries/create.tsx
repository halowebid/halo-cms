import type { MediaAsset, PostType, RelationOption } from "@/types/content"

import { EntryEditor } from "./editor"

export function CreateEntry({
  postType,
  relationOptions,
  mediaAssets,
}: {
  postType: PostType
  relationOptions?: Record<string, RelationOption[]>
  mediaAssets?: MediaAsset[]
}) {
  return (
    <EntryEditor
      postType={postType}
      relationOptions={relationOptions}
      mediaAssets={mediaAssets}
    />
  )
}

export { CreateEntry as default }
