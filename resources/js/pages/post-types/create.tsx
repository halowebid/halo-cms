import type { MouseEvent } from "react"

import { useRef, useState } from "react"

import type { PostType } from "@/types/content"

import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Heading } from "@/components/ui/heading"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"
import { useEventCallback } from "@/hooks/use-event-callback"

import { PostTypeDesigner } from "./designer"

interface Starter {
  key: string
  name: string
  description: string
  definition: PostType
}

export function CreatePostType({ starters }: { starters: Starter[] }) {
  const [preview, setPreview] = useState<Starter | null>(null)
  const [startingPoint, setStartingPoint] = useState<PostType | undefined>()
  const [version, setVersion] = useState(0)
  const dirty = useRef(false)

  function apply(definition?: PostType) {
    if (dirty.current && !window.confirm("Replace your unsaved changes?"))
      return
    setStartingPoint(definition)
    setPreview(null)
    dirty.current = false
    setVersion(version + 1)
    requestAnimationFrame(() => document.getElementById("label")?.focus())
  }

  const setDirty = useEventCallback((value: boolean) => {
    dirty.current = value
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

  const chooser = (
    <Box render={<section aria-labelledby="starter-heading" />}>
      <Stack>
        <Heading
          render={<h2 id="starter-heading">Choose a starting point</h2>}
        />
        <Text tone="muted">
          Preview a starter or begin with a blank definition. Nothing is saved
          until you save the definition.
        </Text>
        <Button variant="outline" onClick={startBlank}>
          Start blank
        </Button>
        {starters.map((starter) => (
          <Button
            id={`preview-starter-${starter.key}`}
            key={starter.key}
            variant="outline"
            value={starter.key}
            onClick={showPreview}
          >
            Preview {starter.name}
          </Button>
        ))}
        {preview && (
          <Box render={<section aria-labelledby="starter-preview-heading" />}>
            <Stack>
              <Heading
                render={<h3 id="starter-preview-heading">{preview.name}</h3>}
              />
              <Text>{preview.description}</Text>
              <Text>
                Singular: {preview.definition.label} · Plural:{" "}
                {preview.definition.plural} · Key: {preview.definition.key} ·
                Type: {preview.definition.kind}
              </Text>
              <Box render={<ul />}>
                {preview.definition.fields.map((field) => (
                  <Box key={field.key} render={<li />}>
                    {field.label} —{" "}
                    {field.kind === "textarea"
                      ? "Long text"
                      : field.kind === "text"
                        ? "Short text"
                        : field.kind}{" "}
                    ({field.required ? "Required" : "Optional"})
                  </Box>
                ))}
              </Box>
              <Button onClick={applyPreview}>Use this template</Button>
              <Button variant="outline" onClick={cancelPreview}>
                Cancel preview
              </Button>
            </Stack>
          </Box>
        )}
      </Stack>
    </Box>
  )

  return (
    <PostTypeDesigner
      key={version}
      startingPoint={startingPoint}
      chooser={chooser}
      onDirtyChange={setDirty}
    />
  )
}

export { CreatePostType as default }
