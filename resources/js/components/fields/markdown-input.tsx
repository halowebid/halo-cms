import { createElement } from "react"

import { Box } from "@/components/ui/box"
import { Text } from "@/components/ui/text"
import { isString } from "@/lib/stylex"

import { markdownLines } from "./markdown-preview-data"

export function MarkdownPreview({ source }: { source: string }) {
  return (
    <>
      <Text size="small" tone="muted">
        Preview
      </Text>
      <Box render={<section aria-label="Markdown preview" />}>
        {markdownLines(source).map((line, index) =>
          createElement(
            line.heading ? `h${Math.min(6, line.heading + 1)}` : "p",
            { key: index },
            line.parts.map((part, partIndex) =>
              isString(part) ? (
                part
              ) : "strong" in part ? (
                <strong key={partIndex}>{part.strong}</strong>
              ) : (
                <a key={partIndex} href={part.href}>
                  {part.label}
                </a>
              ),
            ),
          ),
        )}
      </Box>
    </>
  )
}
