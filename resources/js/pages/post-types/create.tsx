import type { MouseEvent } from "react"

import { Link } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"
import { useRef, useState } from "react"

import type { PostType, RoleSummary, TypeOption } from "@/types/content"

import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Heading } from "@/components/ui/heading"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"
import { DiscardDialog } from "@/components/unsaved-changes"
import { useEventCallback } from "@/hooks/use-event-callback"
import { Workspace } from "@/layouts/workspace"
import { fieldKindLabel } from "@/lib/field-kinds"

import {
  type ACFImportItem,
  ACFImportPanel,
  SchemaImportPanel,
} from "./acf-import-panel"
import { PostTypeDesigner } from "./designer"

interface Starter {
  key: string
  name: string
  description: string
  definition: PostType
}

export function CreatePostType({
  starters,
  availableTypes,
  roles,
  importedDefinition,
  importReport,
  matchedTypeId,
}: {
  starters: Starter[]
  availableTypes?: TypeOption[]
  roles?: RoleSummary[]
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
                render={<h3 id="starter-preview-heading">{preview.name}</h3>}
              />
              <Text>{preview.description}</Text>
              <Text tone="muted" size="small">
                Singular: {preview.definition.label} · Plural:{" "}
                {preview.definition.plural} · Key: {preview.definition.key} ·
                Type: {preview.definition.kind}
              </Text>
              <Box render={<ul />}>
                {preview.definition.fields.map((field) => (
                  <Box key={field.key} render={<li />}>
                    {field.label} — {fieldKindLabel(field.kind)} (
                    {field.required ? "Required" : "Optional"})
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

  const designerKey = `${version}-${importedDefinition?.key ?? ""}-${importReport?.length ?? 0}`

  return (
    <PostTypeDesigner
      key={designerKey}
      startingPoint={activeStartingPoint}
      imported={!override.active && Boolean(importedDefinition)}
      availableTypes={availableTypes}
      roles={roles}
      chooser={chooser}
      onDirtyChange={setDirty}
    />
  )
}

const styles = stylex.create({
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
