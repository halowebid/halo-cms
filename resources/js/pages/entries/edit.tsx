import type {
  EditorialComment,
  EditorialReview,
  Entry,
  EntryRevision,
  InverseReference,
  MediaAsset,
  PostType,
  RelationOption,
  TaxonomyWithTerms,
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
  taxonomies,
  assignedTermIds,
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
  taxonomies?: TaxonomyWithTerms[]
  assignedTermIds?: string[]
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
      taxonomies={taxonomies}
      assignedTermIds={assignedTermIds}
      editorialReview={editorialReview}
      editorialComments={editorialComments}
    />
  )
}

export { EditEntry as default }
