import type {
  Entry,
  EntryRevision,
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
  revisions,
}: {
  postType: PostType
  entry: Entry
  relationOptions?: Record<string, RelationOption[]>
  inverseReferences?: InverseReference[]
  revisions?: EntryRevision[]
}) {
  return (
    <EntryEditor
      key={`${entry.id}-${entry.locale ?? ""}-${entry.draftId}`}
      postType={postType}
      entry={entry}
      relationOptions={relationOptions}
      inverseReferences={inverseReferences}
      revisions={revisions}
    />
  )
}

export { EditEntry as default }
