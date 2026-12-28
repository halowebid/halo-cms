import type {
  Entry,
  InverseReference,
  PostType,
  RelationOption,
} from "@/types/content"

import { EntryEditor } from "./editor"

export function EditEntry({
  postType,
  entry,
  relationOptions,
  inverseReferences,
}: {
  postType: PostType
  entry: Entry
  relationOptions?: Record<string, RelationOption[]>
  inverseReferences?: InverseReference[]
}) {
  return (
    <EntryEditor
      key={`${entry.id}-${entry.locale ?? ""}-${entry.draftId}`}
      postType={postType}
      entry={entry}
      relationOptions={relationOptions}
      inverseReferences={inverseReferences}
    />
  )
}

export { EditEntry as default }
