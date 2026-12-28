import type { PostType, RelationOption } from "@/types/content"

import { EntryEditor } from "./editor"

export function CreateEntry({
  postType,
  relationOptions,
}: {
  postType: PostType
  relationOptions?: Record<string, RelationOption[]>
}) {
  return <EntryEditor postType={postType} relationOptions={relationOptions} />
}

export { CreateEntry as default }
