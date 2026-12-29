import type {
  Entry,
  EntryRevision,
  InverseReference,
  MediaAsset,
  PostType,
  RelationOption,
  TaxonomyWithTerms,
} from "@/types/content"

import { EntryEditor } from "./editor"

export function EditEntry({
  postType,
  entry,
  relationOptions,
  mediaAssets,
  inverseReferences,
  revisions,
  taxonomies,
  assignedTermIds,
}: {
  postType: PostType
  entry: Entry
  relationOptions?: Record<string, RelationOption[]>
  mediaAssets?: MediaAsset[]
  inverseReferences?: InverseReference[]
  revisions?: EntryRevision[]
  taxonomies?: TaxonomyWithTerms[]
  assignedTermIds?: string[]
}) {
  return (
    <EntryEditor
      key={`${entry.id}-${entry.locale ?? ""}-${entry.draftId}`}
      postType={postType}
      entry={entry}
      relationOptions={relationOptions}
      mediaAssets={mediaAssets}
      inverseReferences={inverseReferences}
      revisions={revisions}
      taxonomies={taxonomies}
      assignedTermIds={assignedTermIds}
    />
  )
}

export { EditEntry as default }
