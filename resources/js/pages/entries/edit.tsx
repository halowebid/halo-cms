import type { Entry, PostType } from "@/types/content"

import { EntryEditor } from "./editor"

export function EditEntry({
  postType,
  entry,
}: {
  postType: PostType
  entry: Entry
}) {
  return (
    <EntryEditor
      key={`${entry.id}-${entry.draftId}`}
      postType={postType}
      entry={entry}
    />
  )
}

export { EditEntry as default }
