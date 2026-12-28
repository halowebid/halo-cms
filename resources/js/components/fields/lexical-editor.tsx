import type { ChangeEvent } from "react"

import { $createCodeNode } from "@lexical/code"
import { TOGGLE_LINK_COMMAND } from "@lexical/link"
import {
  INSERT_ORDERED_LIST_COMMAND,
  INSERT_UNORDERED_LIST_COMMAND,
} from "@lexical/list"
import { LexicalComposer } from "@lexical/react/LexicalComposer"
import { useLexicalComposerContext } from "@lexical/react/LexicalComposerContext"
import { ContentEditable } from "@lexical/react/LexicalContentEditable"
import { LexicalErrorBoundary } from "@lexical/react/LexicalErrorBoundary"
import { HistoryPlugin } from "@lexical/react/LexicalHistoryPlugin"
import { LinkPlugin } from "@lexical/react/LexicalLinkPlugin"
import { ListPlugin } from "@lexical/react/LexicalListPlugin"
import { OnChangePlugin } from "@lexical/react/LexicalOnChangePlugin"
import { RichTextPlugin } from "@lexical/react/LexicalRichTextPlugin"
import { TablePlugin } from "@lexical/react/LexicalTablePlugin"
import { $createHeadingNode, $createQuoteNode } from "@lexical/rich-text"
import { $setBlocksType } from "@lexical/selection"
import { INSERT_TABLE_COMMAND } from "@lexical/table"
import * as stylex from "@stylexjs/stylex"
import {
  $createParagraphNode,
  $getSelection,
  $insertNodes,
  $isRangeSelection,
  type EditorState,
  FORMAT_TEXT_COMMAND,
  REDO_COMMAND,
  type SerializedEditorState,
  UNDO_COMMAND,
} from "lexical"
import { useState, useSyncExternalStore } from "react"

import type { Field, FieldValue, JsonValue, MediaAsset } from "@/types/content"

import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { HStack } from "@/components/ui/hstack"
import { Input } from "@/components/ui/input"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"
import { useEventCallback } from "@/hooks/use-event-callback"
import { isNumber, isString } from "@/lib/stylex"
import { tokens } from "@/styles/tokens.stylex"

import {
  createImageNode,
  extractPlainWords,
  nodesForPreset,
  serializeInitialEditorState,
} from "./lexical-nodes"

const emptyAssets: MediaAsset[] = []

function subscribeClient() {
  return () => undefined
}

function isBrowser() {
  return true
}

function isServer() {
  return false
}

type JsonContainer =
  | {
      kind: "object"
      target: Record<string, JsonValue>
      key: string
      value: unknown
    }
  | { kind: "array"; target: JsonValue[]; index: number; value: unknown }

function normalizeJsonTree(raw: SerializedEditorState): JsonValue {
  const root: Record<string, JsonValue> = {}

  const stack: JsonContainer[] = Object.entries(raw).map(
    ([key, rawVal]: [string, unknown]) => ({
      kind: "object",
      target: root,
      key,
      value: rawVal,
    }),
  )

  while (stack.length > 0) {
    const task = stack.pop()

    if (!task) continue

    const val = task.value
    let resolved: JsonValue = null

    if (val === null || val === undefined) {
      resolved = null
    } else if (
      isString(val) ||
      isNumber(val) ||
      val === true ||
      val === false
    ) {
      resolved = val
    } else if (Array.isArray(val)) {
      const arr: JsonValue[] = []

      resolved = arr

      for (let i = 0; i < val.length; i++) {
        arr.push(null)
        stack.push({ kind: "array", target: arr, index: i, value: val[i] })
      }
    } else if (val instanceof Object) {
      const obj: Record<string, JsonValue> = {}

      resolved = obj

      for (const [k, v] of Object.entries(val)) {
        stack.push({ kind: "object", target: obj, key: k, value: v })
      }
    }

    if (task.kind === "object") {
      task.target[task.key] = resolved
    } else {
      task.target[task.index] = resolved
    }
  }

  return root
}

function onLexicalError(error: Error) {
  throw error
}

export function RichTextFieldInput({
  field,
  value,
  onChange,
  preview,
  controlId,
  describedBy,
  mediaAssets = emptyAssets,
}: {
  field: Field
  value: FieldValue | undefined
  onChange?: (value: FieldValue) => void
  preview?: boolean
  controlId?: string
  describedBy?: string
  mediaAssets?: MediaAsset[]
}) {
  const hydrated = useSyncExternalStore(subscribeClient, isBrowser, isServer)
  const preset = field.constraints?.editorPreset ?? "article"
  const [wordCount, setWordCount] = useState(() => extractPlainWords(value))

  const [initialConfig] = useState(() => ({
    namespace: `halo-rt-${field.id}`,
    editable: !preview,
    nodes: nodesForPreset(preset),
    editorState: serializeInitialEditorState(value),
    onError: onLexicalError,
  }))

  const handleEditorChange = useEventCallback((editorState: EditorState) => {
    if (preview || !onChange) return
    const nextValue = normalizeJsonTree(editorState.toJSON())

    setWordCount(extractPlainWords(nextValue))
    onChange(nextValue)
  })

  if (!hydrated) {
    return (
      <Box render={<div id={controlId} {...stylex.props(styles.fallback)} />}>
        <Text size="small" tone="muted">
          Rich text editor ({preset} preset) — {wordCount} words.
        </Text>
      </Box>
    )
  }

  return (
    <Box render={<div {...stylex.props(styles.wrapper)} />}>
      <LexicalComposer initialConfig={initialConfig}>
        {!preview && (
          <LexicalToolbar mediaAssets={mediaAssets} preset={preset} />
        )}
        <Box render={<div {...stylex.props(styles.surface)} />}>
          <RichTextPlugin
            contentEditable={
              <ContentEditable
                id={controlId}
                aria-label={field.label || "Rich text editor"}
                aria-describedby={describedBy}
                {...stylex.props(styles.editable)}
              />
            }
            ErrorBoundary={LexicalErrorBoundary}
          />
        </Box>
        <HistoryPlugin />
        <LinkPlugin />
        {preset !== "compact" && <ListPlugin />}
        {preset !== "compact" && <TablePlugin />}
        <OnChangePlugin ignoreSelectionChange onChange={handleEditorChange} />
      </LexicalComposer>
      <Box render={<div {...stylex.props(styles.footer)} />}>
        <Text size="small" tone="muted">
          Preset: {preset} · {wordCount} {wordCount === 1 ? "word" : "words"}
        </Text>
      </Box>
    </Box>
  )
}

export function LexicalToolbar({
  preset,
  mediaAssets,
}: {
  preset: "compact" | "article" | "page"
  mediaAssets: MediaAsset[]
}) {
  const [editor] = useLexicalComposerContext()
  const [linkOpen, setLinkOpen] = useState(false)
  const [linkUrl, setLinkUrl] = useState("")

  const formatBold = useEventCallback(() => {
    editor.dispatchCommand(FORMAT_TEXT_COMMAND, "bold")
  })

  const formatItalic = useEventCallback(() => {
    editor.dispatchCommand(FORMAT_TEXT_COMMAND, "italic")
  })

  const formatUnderline = useEventCallback(() => {
    editor.dispatchCommand(FORMAT_TEXT_COMMAND, "underline")
  })

  const formatStrike = useEventCallback(() => {
    editor.dispatchCommand(FORMAT_TEXT_COMMAND, "strikethrough")
  })

  const formatInlineCode = useEventCallback(() => {
    editor.dispatchCommand(FORMAT_TEXT_COMMAND, "code")
  })

  const toggleLinkBar = useEventCallback(() => {
    setLinkOpen((open) => !open)
  })

  const changeLinkUrl = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      setLinkUrl(event.target.value)
    },
  )

  const applyLink = useEventCallback(() => {
    const trimmed = linkUrl.trim()

    editor.dispatchCommand(
      TOGGLE_LINK_COMMAND,
      trimmed.length > 0 ? trimmed : null,
    )
    setLinkOpen(false)
    setLinkUrl("")
  })

  const removeLink = useEventCallback(() => {
    editor.dispatchCommand(TOGGLE_LINK_COMMAND, null)
    setLinkOpen(false)
    setLinkUrl("")
  })

  const undo = useEventCallback(() => {
    editor.dispatchCommand(UNDO_COMMAND, undefined)
  })

  const redo = useEventCallback(() => {
    editor.dispatchCommand(REDO_COMMAND, undefined)
  })

  return (
    <Box
      render={
        <div
          role="toolbar"
          aria-label="Rich text formatting"
          {...stylex.props(styles.toolbar)}
        />
      }
    >
      <Stack>
        <HStack>
          <Button type="button" size="sm" variant="ghost" onClick={undo}>
            Undo
          </Button>
          <Button type="button" size="sm" variant="ghost" onClick={redo}>
            Redo
          </Button>
          <Button type="button" size="sm" variant="ghost" onClick={formatBold}>
            Bold
          </Button>
          <Button
            type="button"
            size="sm"
            variant="ghost"
            onClick={formatItalic}
          >
            Italic
          </Button>
          <Button
            type="button"
            size="sm"
            variant="ghost"
            onClick={formatUnderline}
          >
            Underline
          </Button>
          <Button
            type="button"
            size="sm"
            variant="ghost"
            onClick={formatStrike}
          >
            Strike
          </Button>
          <Button
            type="button"
            size="sm"
            variant="ghost"
            onClick={formatInlineCode}
          >
            Code
          </Button>
          <Button
            type="button"
            size="sm"
            variant="ghost"
            onClick={toggleLinkBar}
          >
            Link
          </Button>
        </HStack>
        {preset !== "compact" && <LexicalBlockBar mediaAssets={mediaAssets} />}
        {linkOpen && (
          <HStack>
            <Input
              aria-label="Link URL"
              value={linkUrl}
              placeholder="https://example.com or /about"
              onChange={changeLinkUrl}
            />
            <Button
              type="button"
              size="sm"
              variant="outline"
              onClick={applyLink}
            >
              Apply link
            </Button>
            <Button
              type="button"
              size="sm"
              variant="ghost"
              onClick={removeLink}
            >
              Unlink
            </Button>
          </HStack>
        )}
      </Stack>
    </Box>
  )
}

export function LexicalBlockBar({
  mediaAssets,
}: {
  mediaAssets: MediaAsset[]
}) {
  const [editor] = useLexicalComposerContext()
  const images = mediaAssets.filter((asset) => asset.isImage)

  const setParagraph = useEventCallback(() => {
    editor.update(() => {
      const selection = $getSelection()

      if ($isRangeSelection(selection)) {
        $setBlocksType(selection, () => $createParagraphNode())
      }
    })
  })

  const setH2 = useEventCallback(() => {
    editor.update(() => {
      const selection = $getSelection()

      if ($isRangeSelection(selection)) {
        $setBlocksType(selection, () => $createHeadingNode("h2"))
      }
    })
  })

  const setH3 = useEventCallback(() => {
    editor.update(() => {
      const selection = $getSelection()

      if ($isRangeSelection(selection)) {
        $setBlocksType(selection, () => $createHeadingNode("h3"))
      }
    })
  })

  const setQuote = useEventCallback(() => {
    editor.update(() => {
      const selection = $getSelection()

      if ($isRangeSelection(selection)) {
        $setBlocksType(selection, () => $createQuoteNode())
      }
    })
  })

  const setCodeBlock = useEventCallback(() => {
    editor.update(() => {
      const selection = $getSelection()

      if ($isRangeSelection(selection)) {
        $setBlocksType(selection, () => $createCodeNode())
      }
    })
  })

  const insertBulletList = useEventCallback(() => {
    editor.dispatchCommand(INSERT_UNORDERED_LIST_COMMAND, undefined)
  })

  const insertNumberList = useEventCallback(() => {
    editor.dispatchCommand(INSERT_ORDERED_LIST_COMMAND, undefined)
  })

  const insertTable = useEventCallback(() => {
    editor.dispatchCommand(INSERT_TABLE_COMMAND, {
      columns: "3",
      rows: "3",
      includeHeaders: true,
    })
  })

  const insertImage = useEventCallback(
    (event: ChangeEvent<HTMLSelectElement>) => {
      const assetId = event.target.value

      if (!assetId) return

      const asset = images.find((item) => item.id === assetId)

      if (!asset) return

      editor.update(() => {
        const node = createImageNode(
          asset.id,
          asset.altText.length > 0 ? asset.altText : asset.name,
          asset.caption,
        )

        $insertNodes([node])
      })
      event.target.value = ""
    },
  )

  return (
    <HStack>
      <Button type="button" size="sm" variant="outline" onClick={setParagraph}>
        P
      </Button>
      <Button type="button" size="sm" variant="outline" onClick={setH2}>
        H2
      </Button>
      <Button type="button" size="sm" variant="outline" onClick={setH3}>
        H3
      </Button>
      <Button type="button" size="sm" variant="outline" onClick={setQuote}>
        Quote
      </Button>
      <Button type="button" size="sm" variant="outline" onClick={setCodeBlock}>
        Code block
      </Button>
      <Button
        type="button"
        size="sm"
        variant="outline"
        onClick={insertBulletList}
      >
        Bullets
      </Button>
      <Button
        type="button"
        size="sm"
        variant="outline"
        onClick={insertNumberList}
      >
        Numbers
      </Button>
      <Button type="button" size="sm" variant="outline" onClick={insertTable}>
        Table
      </Button>
      {images.length > 0 && (
        <select
          aria-label="Insert image from media library"
          defaultValue=""
          onChange={insertImage}
          {...stylex.props(styles.select)}
        >
          <option value="">Insert image...</option>
          {images.map((asset) => (
            <option key={asset.id} value={asset.id}>
              {asset.name}
            </option>
          ))}
        </select>
      )}
    </HStack>
  )
}

const styles = stylex.create({
  wrapper: {
    borderColor: tokens["--input"],
    borderRadius: tokens["--radius"],
    borderStyle: "solid",
    borderWidth: 1,
    backgroundColor: tokens["--background"],
  },
  fallback: {
    borderColor: tokens["--input"],
    borderRadius: tokens["--radius"],
    borderStyle: "solid",
    borderWidth: 1,
    padding: "0.75rem",
    minBlockSize: "8rem",
  },
  toolbar: {
    borderBlockEndColor: tokens["--border"],
    borderBlockEndStyle: "solid",
    borderBlockEndWidth: 1,
    padding: `calc(${tokens["--spacing"]} * 2)`,
  },
  surface: {
    padding: `calc(${tokens["--spacing"]} * 3)`,
  },
  editable: {
    minBlockSize: "10rem",
    outline: "none",
    color: tokens["--foreground"],
  },
  footer: {
    borderBlockStartColor: tokens["--border"],
    borderBlockStartStyle: "solid",
    borderBlockStartWidth: 1,
    padding: `calc(${tokens["--spacing"]} * 2)`,
  },
  select: {
    borderColor: tokens["--input"],
    borderRadius: tokens["--radius"],
    borderStyle: "solid",
    borderWidth: 1,
    backgroundColor: tokens["--background"],
    color: tokens["--foreground"],
    padding: "0.3rem 0.5rem",
    fontSize: "0.875rem",
  },
})
