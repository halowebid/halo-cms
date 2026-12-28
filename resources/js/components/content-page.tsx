import { Box } from "@/components/ui/box"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"

export function FormErrors({ errors }: { errors: Record<string, string> }) {
  const messages = Object.entries(errors)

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
