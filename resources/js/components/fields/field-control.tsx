import type { ChangeEvent } from "react"

import type { Field, FieldValue } from "@/types/content"

import { Checkbox } from "@/components/ui/checkbox"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"
import { Textarea } from "@/components/ui/textarea"
import { useEventCallback } from "@/hooks/use-event-callback"

interface Props {
  field: Field
  value: FieldValue | undefined
  onChange?: (value: FieldValue) => void
  preview?: boolean
  controlId?: string
  error?: string
}

export function FieldControl({
  field,
  value,
  onChange,
  preview = false,
  controlId,
  error,
}: Props) {
  const id = controlId ?? `field-${field.id}`
  const errorId = error ? `${id}-error` : undefined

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
        error={error}
      />
      {error && (
        <Text id={errorId} role="alert" tone="destructive">
          {error}
        </Text>
      )}
    </Stack>
  )
}

export function FieldInput({
  field,
  value,
  onChange,
  preview,
  controlId,
  error,
}: Props) {
  const errorId = error ? `${controlId}-error` : undefined
  const invalid = error ? true : undefined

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
        aria-invalid={invalid}
        aria-describedby={errorId}
        onCheckedChange={changeBoolean}
      />
    )

  if (field.kind === "textarea")
    return (
      <Textarea
        id={controlId}
        value={value == null ? "" : String(value)}
        disabled={preview}
        aria-invalid={invalid}
        aria-describedby={errorId}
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
      aria-invalid={invalid}
      aria-describedby={errorId}
      onChange={changeText}
    />
  )
}
