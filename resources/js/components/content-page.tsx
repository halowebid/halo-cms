import { Box } from "@/components/ui/box"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"

export function FormErrors({
  errors,
  excludeFields,
}: {
  errors: Record<string, string>
  excludeFields?: { key: string }[]
}) {
  const hidden = excludeFields
    ? new Set(excludeFields.map((field) => field.key))
    : undefined

  const messages = Object.entries(errors).filter(([key]) => {
    if (!hidden) return true

    const rootKey = key.split(".")[0] ?? key

    return !hidden.has(key) && !hidden.has(rootKey)
  })

  if (messages.length === 0) return null

  return (
    <Box role="alert">
      <Stack>
        {messages.map(([key, value]) => (
          <Text key={key} tone="destructive">
            {value}
          </Text>
        ))}
      </Stack>
    </Box>
  )
}
