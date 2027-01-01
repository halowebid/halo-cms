import type { MouseEvent } from "react"

import { Link } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"
import { useRef, useState } from "react"

import type {
  CustomFieldRegistration,
  PostType,
  RoleSummary,
  TypeOption,
} from "@/types/content"

import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Heading } from "@/components/ui/heading"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"
import { DiscardDialog } from "@/components/unsaved-changes"
import { useEventCallback } from "@/hooks/use-event-callback"
import { Workspace } from "@/layouts/workspace"
import { fieldKindLabel } from "@/lib/field-kinds"
import { tokens } from "@/styles/tokens.stylex"

import {
  type ACFImportItem,
  ACFImportPanel,
  SchemaImportPanel,
} from "./acf-import-panel"
import { PostTypeDesigner } from "./designer"
import { FieldIcon, IconLabel } from "./field-icon"

interface Starter {
  key: string
  name: string
  description: string
  companions: TypeOption[]
  definition: PostType
}

export function CreatePostType({
  starters,
  availableTypes,
  roles,
  customFields,
  importedDefinition,
  importReport,
  matchedTypeId,
}: {
  starters: Starter[]
  availableTypes?: TypeOption[]
  roles?: RoleSummary[]
  customFields?: CustomFieldRegistration[]
  importedDefinition?: PostType
  importReport?: ACFImportItem[]
  matchedTypeId?: string
}) {
  const [preview, setPreview] = useState<Starter | null>(null)

  const [override, setOverride] = useState<{
    active: boolean
    definition?: PostType
  }>({ active: false })

  const [version, setVersion] = useState(0)
  const dirty = useRef(false)

  const [replacement, setReplacement] = useState<{
    definition?: PostType
  } | null>(null)

  function apply(definition?: PostType) {
    if (dirty.current) {
      setReplacement({ definition })

      return
    }

    setOverride({ active: true, definition })
    setPreview(null)
    dirty.current = false
    setVersion(version + 1)
    requestAnimationFrame(() => document.getElementById("label")?.focus())
  }

  const setDirty = useEventCallback((value: boolean) => {
    dirty.current = value
  })

  const cancelReplacement = useEventCallback(() => setReplacement(null))

  const replace = useEventCallback(() => {
    dirty.current = false
    apply(replacement?.definition)
  })

  const startBlank = useEventCallback(() => apply())
  const applyPreview = useEventCallback(() => apply(preview?.definition))

  const showPreview = useEventCallback(
    (event: MouseEvent<HTMLButtonElement>) => {
      setPreview(
        starters.find((starter) => starter.key === event.currentTarget.value) ??
          null,
      )
      requestAnimationFrame(() =>
        document.getElementById("starter-preview-heading")?.focus(),
      )
    },
  )

  const cancelPreview = useEventCallback(() => {
    const key = preview?.key
    setPreview(null)
    requestAnimationFrame(() =>
      document.getElementById(`preview-starter-${key}`)?.focus(),
    )
  })

  if (matchedTypeId) {
    return (
      <Workspace title="ACF import preview">
        <Stack>
          <Text>This field group matches an existing post type.</Text>
          <Button
            render={
              <Link
                href={`/dashboard/post-types/${encodeURIComponent(matchedTypeId)}/edit`}
              />
            }
          >
            Edit existing post type
          </Button>
          <ACFImportPanel report={importReport} />
        </Stack>
      </Workspace>
    )
  }

  const chooser = (
    <Box render={<section aria-labelledby="starter-heading" />}>
      <Stack>
        <Box render={<div {...stylex.props(styles.options)} />}>
          <Text id="starter-heading" tone="muted" size="small">
            Start from a template
          </Text>
          {starters.map((starter) => (
            <Button
              id={`preview-starter-${starter.key}`}
              key={starter.key}
              size="sm"
              aria-label={`Preview ${starter.name}`}
              aria-pressed={preview?.key === starter.key}
              variant={preview?.key === starter.key ? "default" : "outline"}
              value={starter.key}
              onClick={showPreview}
            >
              {starter.name}
            </Button>
          ))}

          <Button size="sm" variant="ghost" onClick={startBlank}>
            Start blank
          </Button>
        </Box>
        {preview && (
          <Box render={<section aria-labelledby="starter-preview-heading" />}>
            <Stack>
              <Heading
                render={
                  <h2 id="starter-preview-heading" tabIndex={-1}>
                    {preview.name} · {preview.definition.fields.length} fields
                  </h2>
                }
              />
              <Text>{preview.description}</Text>
              <Text>Singular name: {preview.definition.label}</Text>
              <Text>Plural name: {preview.definition.plural}</Text>
              <Text>Post type key: {preview.definition.key}</Text>
              <Text size="small" tone="muted">
                Linked post types:{" "}
                {preview.companions.map((item) => item.plural).join(", ")}.
                Saving creates missing drafts for the links you keep. Existing
                types are reused.
              </Text>
              <Box render={<ul {...stylex.props(styles.fields)} />}>
                {preview.definition.fields.map((field) => (
                  <Box
                    key={field.key}
                    render={<li {...stylex.props(styles.field)} />}
                  >
                    <strong>{field.label}</strong>
                    <Text tone="muted" size="small">
                      <IconLabel>
                        <FieldIcon
                          kind={field.kind}
                          constraints={field.constraints}
                        />{" "}
                        {fieldKindLabel(field.kind)}
                        {field.required ? " · Required" : " · Optional"}
                      </IconLabel>
                    </Text>
                    {field.kind === "relation" && (
                      <Text size="small">
                        Links to{" "}
                        {field.constraints?.cardinality === "many"
                          ? "multiple entries"
                          : "one entry"}{" "}
                        in{" "}
                        {field.constraints?.targetTypeKey ===
                        preview.definition.key
                          ? preview.definition.plural
                          : (preview.companions.find(
                              (item) =>
                                item.key === field.constraints?.targetTypeKey,
                            )?.plural ?? field.constraints?.targetTypeKey)}
                        .
                      </Text>
                    )}
                    {field.help && field.kind !== "relation" && (
                      <Text size="small">{field.help}</Text>
                    )}
                  </Box>
                ))}
              </Box>
              <Box render={<div {...stylex.props(styles.options)} />}>
                <Button onClick={applyPreview}>Use this template</Button>
                <Button variant="outline" onClick={cancelPreview}>
                  Cancel preview
                </Button>
              </Box>
            </Stack>
          </Box>
        )}
        {replacement && (
          <DiscardDialog
            title="Replace this post type?"
            description="Starting over will discard the names, fields and settings you have not saved."
            onCancel={cancelReplacement}
            onDiscard={replace}
          />
        )}
        <details open={Boolean(importReport)}>
          <summary {...stylex.props(styles.summary)}>
            Import JSON from Halo CMS or ACF
          </summary>
          <Box render={<div {...stylex.props(styles.imports)} />}>
            <SchemaImportPanel />
            <ACFImportPanel report={importReport} />
          </Box>
        </details>
      </Stack>
    </Box>
  )

  const activeStartingPoint = override.active
    ? override.definition
    : importedDefinition

  const starter = starters.find(
    (item) => item.definition === activeStartingPoint,
  )

  const designerKey = `${version}-${importedDefinition?.key ?? ""}-${importReport?.length ?? 0}`

  return (
    <PostTypeDesigner
      key={designerKey}
      startingPoint={activeStartingPoint}
      starter={starter}
      imported={!override.active && Boolean(importedDefinition)}
      availableTypes={availableTypes}
      roles={roles}
      customFields={customFields}
      chooser={chooser}
      onDirtyChange={setDirty}
    />
  )
}

const styles = stylex.create({
  fields: {
    display: "grid",
    gridTemplateColumns: "repeat(auto-fit,minmax(min(100%,14rem),1fr))",
    gap: "0.75rem",
    padding: 0,
    margin: 0,
    listStyleType: "none",
  },
  field: {
    display: "flex",
    flexDirection: "column",
    gap: "0.25rem",
    padding: "0.875rem",
    backgroundColor: tokens["--muted"],
    borderRadius: tokens["--radius"],
    overflowWrap: "anywhere",
  },
  options: {
    display: "flex",
    alignItems: "center",
    flexWrap: "wrap",
    gap: "0.5rem",
  },
  summary: { cursor: "pointer", fontSize: "0.875rem", lineHeight: "1.75rem" },
  imports: {
    display: "grid",
    gap: "1rem",
    marginBlockStart: "1rem",
    gridTemplateColumns: "repeat(auto-fit, minmax(min(100%, 23rem), 1fr))",
  },
})

export { CreatePostType as default }
