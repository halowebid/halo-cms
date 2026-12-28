import type { ChangeEvent } from "react"

import type { Field, FieldValue } from "@/types/content"

import { Checkbox } from "@/components/ui/checkbox"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Stack } from "@/components/ui/stack"
import { Textarea } from "@/components/ui/textarea"
import { useEventCallback } from "@/hooks/use-event-callback"

interface Props {
  field: Field
  value: FieldValue | undefined
  onChange?: (value: FieldValue) => void
  preview?: boolean
  controlId?: string
}

export function FieldControl({
  field,
  value,
  onChange,
  preview = false,
  controlId,
}: Props) {
  const id = controlId ?? `field-${field.id}`

  return (
    <Stack>
      <Label htmlFor={id}>
        {field.label || "Untitled field"}
        {field.required ? " (required)" : ""}
      </Label>
      <FieldInput
        field={field}
        value={value}
        onChange={onChange}
        preview={preview}
        controlId={id}
      />
    </Stack>
  )
}

export function FieldInput({
  field,
  value,
  onChange,
  preview,
  controlId,
}: Props) {
  const changeText = useEventCallback(
    (event: ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) => {
      if (field.kind === "integer") {
        onChange?.(
          event.target.value === "" ? null : Number(event.target.value),
        )
      } else {
        onChange?.(event.target.value)
      }
    },
  )

  const changeBoolean = useEventCallback((checked: boolean) => {
    onChange?.(checked)
  })

  if (field.kind === "boolean")
    return (
      <Checkbox
        id={controlId}
        checked={value === true}
        disabled={preview}
        onCheckedChange={changeBoolean}
      />
    )

  if (field.kind === "textarea")
    return (
      <Textarea
        id={controlId}
        value={value == null ? "" : String(value)}
        disabled={preview}
        onChange={changeText}
      />
    )

  return (
    <Input
      id={controlId}
      type={field.kind === "integer" ? "number" : "text"}
      step={field.kind === "integer" ? 1 : undefined}
      value={value == null ? "" : String(value)}
      disabled={preview}
      onChange={changeText}
    />
  )
}
