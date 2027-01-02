import type { ChangeEvent, KeyboardEvent, MouseEvent } from "react"

import * as stylex from "@stylexjs/stylex"
import { createElement, useRef, useState } from "react"

import type { MediaAsset } from "@/types/content"

import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"
import { Textarea } from "@/components/ui/textarea"
import { useEventCallback } from "@/hooks/use-event-callback"
import { isString } from "@/lib/stylex"

import type { MarkdownCommand } from "./markdown-commands"

import {
  continueMarkdownList,
  formatMarkdown,
  markdownMedia,
} from "./markdown-commands"
import { markdownLines } from "./markdown-preview-data"

const styles = stylex.create({
  controls: { display: "flex", flexWrap: "wrap", gap: "0.25rem" },
})

const commands: { label: string; command: MarkdownCommand }[] = [
  { label: "Bold", command: "bold" },
  { label: "Italic", command: "italic" },
  { label: "Underline", command: "underline" },
  { label: "Strikethrough", command: "strike" },
  { label: "Link", command: "link" },
  { label: "Heading 1", command: "heading1" },
  { label: "Heading 2", command: "heading2" },
  { label: "Heading 3", command: "heading3" },
  { label: "Heading 4", command: "heading4" },
  { label: "Heading 5", command: "heading5" },
  { label: "Heading 6", command: "heading6" },
  { label: "Quote", command: "quote" },
  { label: "Code block", command: "code" },
  { label: "Bulleted list", command: "bullet" },
  { label: "Numbered list", command: "numbered" },
]

interface MarkdownSourceProps {
  mediaAssets?: MediaAsset[]
  id?: string
  value: string
  onChange?: (value: string) => void
  disabled?: boolean
  minLength?: number
  maxLength?: number
  error?: string
  describedBy?: string
}

export function MarkdownSource({
  mediaAssets,
  id,
  value,
  onChange,
  disabled,
  minLength,
  maxLength,
  error,
  describedBy,
}: MarkdownSourceProps) {
  const [view, setView] = useState("Source and preview")
  const [expanded, setExpanded] = useState(false)

  const changeView = useEventCallback((event: MouseEvent<HTMLButtonElement>) =>
    setView(event.currentTarget.value),
  )

  const toggleExpanded = useEventCallback(() =>
    setExpanded((current) => !current),
  )

  const textareaRef = useRef<HTMLTextAreaElement>(null)

  function applyEdit(edit: {
    start: number
    end: number
    text: string
    selectionStart: number
    selectionEnd: number
  }) {
    const textarea = textareaRef.current

    if (
      !textarea ||
      disabled ||
      (maxLength != null &&
        textarea.value.length - (edit.end - edit.start) + edit.text.length >
          maxLength)
    )
      return
    textarea.focus()
    textarea.setSelectionRange(edit.start, edit.end)

    // insertText preserves native undo history in browsers that support it.
    if (!document.execCommand("insertText", false, edit.text)) {
      textarea.setRangeText(edit.text, edit.start, edit.end, "end")
      onChange?.(textarea.value)
    }

    textarea.setSelectionRange(
      edit.start + edit.selectionStart,
      edit.start + edit.selectionEnd,
    )
  }

  const insertMedia = useEventCallback((asset: MediaAsset) => {
    const textarea = textareaRef.current

    if (textarea)
      applyEdit(
        markdownMedia(
          textarea.value,
          textarea.selectionStart,
          textarea.selectionEnd,
          asset,
        ),
      )
  })

  const handleChange = useEventCallback(
    (event: ChangeEvent<HTMLTextAreaElement>) => {
      onChange?.(event.target.value)
    },
  )

  const handleCommand = useEventCallback(
    (event: MouseEvent<HTMLButtonElement>) => {
      const textarea = textareaRef.current

      const command = commands.find(
        (item) => item.command === event.currentTarget.value,
      )?.command

      if (textarea && command)
        applyEdit(
          formatMarkdown(
            textarea.value,
            textarea.selectionStart,
            textarea.selectionEnd,
            command,
          ),
        )
    },
  )

  const handleKeyDown = useEventCallback(
    (event: KeyboardEvent<HTMLTextAreaElement>) => {
      if (
        event.key !== "Enter" ||
        event.shiftKey ||
        event.altKey ||
        event.ctrlKey ||
        event.metaKey ||
        event.nativeEvent.isComposing
      )
        return
      const textarea = event.currentTarget

      if (textarea.selectionStart !== textarea.selectionEnd) return
      const edit = continueMarkdownList(textarea.value, textarea.selectionStart)

      if (!edit) return
      event.preventDefault()
      applyEdit(edit)
    },
  )

  return (
    <Stack>
      <fieldset aria-label="Markdown view" {...stylex.props(styles.controls)}>
        {["Source only", "Preview only", "Source and preview"].map((mode) => (
          <Button
            key={mode}
            type="button"
            size="sm"
            variant="outline"
            value={mode}
            aria-pressed={view === mode}
            onClick={changeView}
          >
            {mode}
          </Button>
        ))}
        {view !== "Preview only" && (
          <Button
            type="button"
            size="sm"
            variant="outline"
            onClick={toggleExpanded}
          >
            {expanded ? "Collapse Markdown" : "Expand Markdown"}
          </Button>
        )}
      </fieldset>
      <Box render={<div hidden={view === "Preview only" && !error} />}>
        <fieldset
          aria-label="Markdown formatting"
          {...stylex.props(styles.controls)}
        >
          {commands.map(({ label, command }) => (
            <Button
              key={command}
              type="button"
              variant="outline"
              size="sm"
              disabled={disabled}
              value={command}
              onClick={handleCommand}
            >
              {label}
            </Button>
          ))}
          {mediaAssets && mediaAssets.length > 0 && !disabled && (
            <MarkdownMedia assets={mediaAssets} onInsert={insertMedia} />
          )}
        </fieldset>
        <Textarea
          ref={textareaRef}
          rows={expanded ? 24 : 6}
          id={id}
          value={value}
          minLength={minLength}
          maxLength={maxLength}
          disabled={disabled}
          aria-invalid={error ? true : undefined}
          aria-describedby={describedBy}
          onChange={handleChange}
          onKeyDown={handleKeyDown}
        />
      </Box>
      {view !== "Source only" && <MarkdownPreview source={value} />}
    </Stack>
  )
}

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

export function MarkdownMedia({
  assets,
  onInsert,
}: {
  assets: MediaAsset[]
  onInsert: (asset: MediaAsset) => void
}) {
  const [open, setOpen] = useState(false)
  const toggle = useEventCallback(() => setOpen((current) => !current))

  const choose = useEventCallback((event: MouseEvent<HTMLButtonElement>) => {
    const asset = assets.find((item) => item.id === event.currentTarget.value)

    if (!asset) return
    setOpen(false)
    onInsert(asset)
  })

  return (
    <>
      <Button
        type="button"
        size="sm"
        variant="outline"
        aria-expanded={open}
        onClick={toggle}
      >
        Insert media
      </Button>
      {open && (
        <Stack>
          <Text>These links require access to the media library.</Text>
          {assets.map((asset) => (
            <Button
              key={asset.id}
              value={asset.id}
              type="button"
              size="sm"
              variant="outline"
              onClick={choose}
            >
              {asset.name}
            </Button>
          ))}
        </Stack>
      )}
    </>
  )
}
