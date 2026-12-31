import type {
  EditorialComment,
  EditorialReview,
  Entry,
  EntryRevision,
  InverseReference,
  MediaAsset,
  PendingReleaseSummary,
  PostType,
  RelationOption,
  ReviewStage,
  ReviewWorkflow,
  StaffAssignee,
} from "@/types/content"

import type { InverseRelation } from "./inverse-relations-panel"

import { EntryEditor, TrashedTranslation } from "./editor"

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
  editorialWorkflow,
  editorialStages,
  assignableStaff,
  pendingReleases,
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
  editorialWorkflow?: ReviewWorkflow | null
  editorialStages?: ReviewStage[]
  assignableStaff?: StaffAssignee[]
  pendingReleases?: PendingReleaseSummary[]
}) {
  if (entry.trashedDraftId) {
    return (
      <TrashedTranslation
        postType={postType}
        entry={entry}
        currentLocale={entry.locale ?? ""}
      />
    )
  }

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
      editorialWorkflow={editorialWorkflow}
      editorialStages={editorialStages}
      assignableStaff={assignableStaff}
      pendingReleases={pendingReleases}
    />
  )
}

export { EditEntry as default }
