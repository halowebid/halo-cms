export type FieldKind =
  | "text"
  | "textarea"
  | "markdown"
  | "slug"
  | "email"
  | "password"
  | "url"
  | "boolean"
  | "integer"
  | "bigint"
  | "decimal"
  | "float"
  | "money"
  | "date"
  | "time"
  | "datetime"
  | "select"
  | "multiselect"
  | "radio"
  | "checkbox_group"
  | "json"
  | "color"
  | "map"
  | "measurement"
  | "computed"
  | "relation"
  | "media"
  | "richtext"
  | "group"
  | "repeater"
  | "flexible"

export interface FieldOption {
  key: string
  label: string
}

export type ConditionOperator =
  | "equals"
  | "not_equals"
  | "empty"
  | "present"
  | "selected"

export interface FieldCondition {
  fieldKey: string
  operator: ConditionOperator
  value?: string
}

export interface FieldLayout {
  id: string
  key: string
  label: string
  fields: Field[]
}

export interface FieldConstraints {
  minLength?: number
  maxLength?: number
  pattern?: string
  min?: number
  max?: number
  step?: number
  minDecimal?: string
  maxDecimal?: string
  scale?: number
  currencies?: string[]
  allowedSchemes?: string[]
  sourceKey?: string
  options?: FieldOption[]
  minItems?: number
  maxItems?: number
  minDate?: string
  maxDate?: string
  notBeforeField?: string
  jsonRoot?: "any" | "object" | "array"
  maxDepth?: number
  targetTypeKey?: string
  cardinality?: "one" | "many"
  inverseKey?: string
  inverseCardinality?: "one" | "many"
  mediaKinds?: ("image" | "file")[]
  editorPreset?: "compact" | "article" | "page"
  allowAlpha?: boolean
  palette?: string[]
  units?: string[]
  formula?: string
}

export interface CustomFieldRegistration {
  pluginId: string
  key: string
  label: string
  valueType: string
}

export interface Field {
  customField?: { pluginId: string; key: string }
  acfFieldKey?: string
  id: string
  key: string
  label: string
  kind: FieldKind
  required: boolean
  booleanDefault?: boolean
  unique?: boolean
  localized?: boolean
  help?: string
  tab?: string
  constraints?: FieldConstraints
  conditions?: FieldCondition[]
  fields?: Field[]
  layouts?: FieldLayout[]
}

export interface PostType {
  acfGroupKey?: string
  id: string
  label: string
  plural: string
  key: string
  kind: "collection" | "singleton"
  locales?: string[]
  defaultLocale?: string
  candidateId: string
  activeId: string
  fields: Field[]
}

export interface MoneyValue {
  amount: string
  currency: string
}

export interface DateTimeValue {
  value: string
  timezone: string
}

export type JsonValue =
  | string
  | number
  | boolean
  | null
  | JsonValue[]
  | { [key: string]: JsonValue }

export type FieldValue = JsonValue

export interface Entry {
  id: string
  title: string
  status: "draft" | "in_trash"
  locale?: string
  availableLocales?: string[]
  trashedLocales?: string[]
  draftId: string
  version?: string
  trashedDraftId?: string
  publishedId?: string
  publicationState?: "draft" | "published" | "modified"
  values: Record<string, FieldValue>
}

export interface RenderedField {
  key: string
  label: string
  kind: string
  value: FieldValue
  html?: string
}

export interface RenderedDocument {
  documentId: string
  typeId: string
  typeKey: string
  typeLabel: string
  typePlural: string
  title: string
  slug: string
  locale: string
  status: string
  publicationState: string
  isPreview: boolean
  description?: string
  seoTitle?: string
  seoDescription?: string
  fields: RenderedField[]
}

export interface PublishedSummary {
  documentId: string
  title: string
  slug: string
  locale: string
  description?: string
}

export interface EntryRevision {
  id: string
  parentId: string
  origin: string
  actor: string
  createdAt: string
  current: boolean
  values: Record<string, FieldValue>
}

export interface RelationOption {
  id: string
  title: string
}

export interface InverseReference {
  documentId: string
  typeId: string
  title: string
  typePlural: string
}

export interface TypeOption {
  draftRevisionId?: string
  key: string
  label: string
  plural: string
}

export interface SchemaChange {
  fieldKey: string
  change: string
  detail: string
}

export interface MigrationReport {
  hasPendingChanges: boolean
  compatible: boolean
  affectedEntries: number
  changes: SchemaChange[]
}

export interface RoleSummary {
  contentActions: Record<string, string[]> | null
  adminPermissions?: string[]
  description: string
  id: string
  key: string
  name: string
  designTypes: boolean
  activateTypes: boolean
  manageContent: boolean
  publishContent: boolean
  contentScope: "own" | "all"
  allowedTypes: string[]
  deniedFields: string[]
  localeRestricted?: boolean
  allowedLocales?: string[]
  localeFieldGrants?: { typeKey: string; locale: string; fields: string[] }[]
  conditionKey?: string
}

export interface MediaFolder {
  id: string
  name: string
  parentId: string
}

export interface MediaAsset {
  id: string
  folderId: string
  name: string
  filename: string
  mimeType: string
  sizeBytes: number
  sha256: string
  width: number
  height: number
  altText: string
  caption: string
  creator: string
  url: string
  isImage: boolean
  referenceCount?: number
}

export interface WPMigrationSite {
  id: string
  name: string
  sourceKind: string
  installation: string
  prefix: string
  timezone: string
  status: string
  creator: string
}

export interface WPMigrationRun {
  id: string
  siteId: string
  mode: string
  status: string
  checkpoint: number
  createdCount: number
  updatedCount: number
  skippedCount: number
  errorCount: number
  actor: string
  createdAt: string
}

export interface InventoryPostType {
  postType: string
  count: number
  byStatus: Record<string, number>
  metaKeys: string[]
  blockTypes: string[]
  sampleIds: string[]
}

export interface InventoryTable {
  name: string
  rows: number
  columns: string[]
}

export interface MigrationInventory {
  sourceKind: string
  installation: string
  prefix: string
  timezone: string
  totalPosts: number
  attachmentCount: number
  languages: string[]
  plugins: string[]
  acfFieldKeys: string[]
  postTypes: InventoryPostType[]
  taxonomies: Record<string, number>
  customTables: InventoryTable[]
  warnings: string[]
}

export interface FieldMappingRule {
  sourcePath: string
  destinationFieldId: string
  transform: string
  tableName?: string
  joinColumn?: string
}

export interface TypeMappingRule {
  sourcePostType: string
  targetTypeId: string
  includeStatuses: string[]
  fields: FieldMappingRule[]
}

export interface MigrationMapping {
  types: TypeMappingRule[]
}

export interface PreviewRecord {
  sourceId: string
  sourceType: string
  locale: string
  title: string
  targetTypeKey: string
  action: "create" | "update" | "skip" | "error" | "conflict"
  pendingRelations?: boolean
  mappedFieldCount: number
  diagnostics: string[]
}

export interface WordPressMigrationReport {
  joins?: {
    sourceType: string
    table: string
    column: string
    rootsBefore: number
    rootsAfter: number
    unmatched: number
    maxChildren: number
    orphans: number
    duplicates: number
  }[]
  planId?: string
  fingerprint?: string
  mode: string
  totalRecords: number
  createdCount: number
  updatedCount: number
  skippedCount: number
  errorCount: number
  records: PreviewRecord[]
}

export interface WPSiteDetail {
  site: WPMigrationSite
  inventory: MigrationInventory
  mapping: MigrationMapping
  lastReport?: WordPressMigrationReport
  runs: WPMigrationRun[]
}

export interface MenuItem {
  id: string
  label: string
  url: string
  openInNewTab?: boolean
}

export interface SiteMenu {
  revision?: string
  id: string
  key: string
  name: string
  location: string
  items: MenuItem[]
}

export interface SiteRedirect {
  id: string
  sourcePath: string
  targetUrl: string
  statusCode: number
  enabled: boolean
  hits: number
  notes: string
}

export interface CutoverCheck {
  key: string
  label: string
  passed: boolean
  detail: string
}

export interface ReconciliationReport {
  siteId: string
  siteName: string
  sourceMappedCount: number
  importedRecordCount: number
  existingDocumentCount: number
  publishedDocumentCount: number
  missingCount: number
  hashDriftCount: number
  orphanedRecordCount: number
  errorCount: number
  legacyRedirectsCreated: number
  readyForCutover: boolean
  reviewApproved: boolean
  reviewId?: string
  checks: CutoverCheck[]
}

export interface APIToken {
  id: string
  name: string
  description?: string
  audience?: string
  tokenPrefix: string
  scopes: string[]
  grants?: Record<string, string[]>
  expiresAt?: string
  createdAt: string
  lastUsedAt: string
  revoked: boolean
  creator: string
}

export interface DeliveryPolicy {
  typeId: string
  typeKey?: string
  publicRead: boolean
  allowedFields: string[]
  privateFields: string[]
  apiVersion: number
  keyAliases: Record<string, string>
  graphqlEnabled: boolean
  updatedAt?: string
}

export interface DeliverySettings {
  graphqlEnabled: boolean
  openapiPublic: boolean
  recordApiHistory: boolean
  maxPageSize: number
  maxDepth: number
  maxQueryCost: number
  updatedAt?: string
}

export interface LocaleItem {
  code: string
  name: string
  isDefault: boolean
  createdAt?: string
}

export interface StaffInvitation {
  id: string
  email: string
  name: string
  roleId?: string
  expiresAt: string
  usedAt?: string
  createdBy: string
  createdAt: string
}

export interface Webhook {
  id: string
  name: string
  url: string
  events: string[]
  typeKeys?: string[]
  headers?: Record<string, string>
  enabled: boolean
  lastStatus: number
  lastError: string
}

export interface EmailTemplate {
  key: string
  subject: string
  textBody: string
  htmlBody: string
  updatedAt?: string
}

export interface InstalledPlugin {
  id: string
  name: string
  version: string
  sdkRange: string
  approvedCapabilities: string[]
  pendingCapabilities: string[]
  enabled: boolean
  serverWorkerEnabled: boolean
  status: string
  lastError?: string
  installedBy: string
  updatedAt?: string
}

export interface SyncedBlock {
  id: string
  name: string
  locale: string
  draftPayload: JsonValue
  publishedPayload?: JsonValue
  draftRevision: string
  publishedRevision?: string
  creator: string
  updatedAt: string
}

export interface AuditEntry {
  id: string
  event: string
  actor: string
  resourceType: string
  resourceId: string
  details?: Record<string, JsonValue>
  createdAt: string
}

export interface AuditPage {
  items: AuditEntry[]
  cutoff: string
  nextCursor?: string
  done: boolean
}

export interface EditorialReview {
  id: string
  documentId: string
  locale: string
  workflowId?: string
  stage: string
  reviewer: string
  assignee?: string
  note: string
  updatedAt: string
}

export interface ReviewStage {
  key: string
  name: string
  color: string
  requirePublishRight: boolean
}

export interface ReviewWorkflow {
  id: string
  name: string
  requiredPublishStage: string
  stages: ReviewStage[]
  typeIds: string[]
  updatedAt?: string
}

export interface StaffAssignee {
  subject: string
  name: string
  email: string
}

export interface PendingReleaseSummary {
  id: string
  name: string
  mode: string
}

export interface ReleaseItem {
  id: string
  releaseId: string
  typeId: string
  typeKey?: string
  typeLabel?: string
  documentId: string
  documentTitle?: string
  locale: string
  action: "publish" | "unpublish"
  unpublishMode: string
  schemaRevision: string
  expectedDraft: string
  expectedPublished: string
  outcome: string
  outcomeDetail?: string
  ready: boolean
  readinessReason?: string
}

export interface Release {
  id: string
  name: string
  mode: "all_required" | "allow_partial"
  status: "pending" | "running" | "done" | "partial" | "failed"
  readiness: "empty" | "ready" | "blocked"
  scheduledAt?: string
  timezone: string
  groupNotifications: boolean
  failureReason?: string
  publishedCount: number
  unpublishedCount: number
  skippedCount: number
  creator: string
  executedBy?: string
  executedAt?: string
  updatedAt: string
  items: ReleaseItem[]
}

export interface RevisionRowDiff {
  rowId: string
  status: "added" | "removed" | "moved" | "changed" | "unchanged"
  leftIndex: number
  rightIndex: number
  leftValue?: string
  rightValue?: string
}

export interface RevisionFieldDiff {
  fieldId?: string
  fieldKey: string
  leftKey?: string
  rightKey?: string
  label: string
  leftLabel?: string
  rightLabel?: string
  renamed?: boolean
  changed: boolean
  leftValue: string
  rightValue: string
  rows?: RevisionRowDiff[]
}

export interface RevisionDiff {
  leftRevisionId: string
  rightRevisionId: string
  fields: RevisionFieldDiff[]
}

export interface EditorialComment {
  id: string
  documentId: string
  locale: string
  author: string
  body: string
  resolved: boolean
  createdAt: string
}

export interface ContactRevision {
  attachments: "" | "off" | "png"
  emailOptional: boolean
  messageOptional: boolean
  emailWhenMessage: string
  version: number
  emailLabel: string
  messageLabel: string
}
