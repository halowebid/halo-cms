import type {
  EditorialComment,
  EditorialReview,
  Entry,
  EntryRevision,
  InverseReference,
  MediaAsset,
  PostType,
  RelationOption,
} from "@/types/content"

import type { InverseRelation } from "./inverse-relations-panel"

import { EntryEditor } from "./editor"

export function EditEntry({
  postType,
  entry,
  relationOptions,
  mediaAssets,
  inverseReferences,
  inverseRelations,
  revisions,
  editorialReview,
  editorialComments,
}: {
  postType: PostType
  entry: Entry
  relationOptions?: Record<string, RelationOption[]>
  mediaAssets?: MediaAsset[]
  inverseReferences?: InverseReference[]
  inverseRelations?: InverseRelation[]
  revisions?: EntryRevision[]
  editorialReview?: EditorialReview
  editorialComments?: EditorialComment[]
}) {
  return (
    <EntryEditor
      key={`${entry.id}-${entry.locale ?? ""}-${entry.draftId}`}
      postType={postType}
      entry={entry}
      relationOptions={relationOptions}
      mediaAssets={mediaAssets}
      inverseReferences={inverseReferences}
      inverseRelations={inverseRelations}
      revisions={revisions}
      editorialReview={editorialReview}
      editorialComments={editorialComments}
    />
  )
}

export { EditEntry as default }
