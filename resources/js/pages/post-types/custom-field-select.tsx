import type { CustomFieldRegistration, Field } from "@/types/content"

import { Label } from "@/components/ui/label"
import {
  Select,
  SelectItem,
  SelectPopup,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { Stack } from "@/components/ui/stack"
import { useEventCallback } from "@/hooks/use-event-callback"

import { customFieldsForKind } from "./custom-fields"

export function CustomFieldSelect({
  localId,
  field,
  registrations,
  locked,
  onUpdate,
}: {
  localId: string
  field: Field
  registrations: CustomFieldRegistration[]
  locked: boolean
  onUpdate: (change: Partial<Field>) => void
}) {
  const matching = customFieldsForKind(registrations, field.kind)
  const binding = field.customField

  const value = binding ? JSON.stringify([binding.pluginId, binding.key]) : ""

  const selected = matching.find(
    (item) => item.pluginId === binding?.pluginId && item.key === binding.key,
  )

  const change = useEventCallback((next: string | null) => {
    const selected = matching.find(
      (item) => JSON.stringify([item.pluginId, item.key]) === next,
    )

    onUpdate({
      customField: selected
        ? { pluginId: selected.pluginId, key: selected.key }
        : undefined,
    })
  })

  if (matching.length === 0 && !binding) return null

  return (
    <Stack>
      <Label htmlFor={`custom-field-${localId}`}>Custom field</Label>
      <Select value={value} onValueChange={change} disabled={locked}>
        <SelectTrigger id={`custom-field-${localId}`}>
          <SelectValue>
            {selected
              ? `${selected.label} · ${selected.pluginId} / ${selected.key}`
              : binding
                ? `${binding.pluginId} / ${binding.key} (unavailable)`
                : "None"}
          </SelectValue>
        </SelectTrigger>
        <SelectPopup>
          <SelectItem value="">None</SelectItem>
          {binding && !selected && (
            <SelectItem value={value}>
              {binding.pluginId} / {binding.key} (unavailable)
            </SelectItem>
          )}
          {matching.map((item) => (
            <SelectItem
              key={JSON.stringify([item.pluginId, item.key])}
              value={JSON.stringify([item.pluginId, item.key])}
            >
              {item.label} · {item.pluginId} / {item.key}
            </SelectItem>
          ))}
        </SelectPopup>
      </Select>
    </Stack>
  )
}
