import { LexicalComposer } from "@lexical/react/LexicalComposer"
import { ContentEditable } from "@lexical/react/LexicalContentEditable"
import { LexicalErrorBoundary } from "@lexical/react/LexicalErrorBoundary"
import { HistoryPlugin } from "@lexical/react/LexicalHistoryPlugin"
import { HorizontalRulePlugin } from "@lexical/react/LexicalHorizontalRulePlugin"
import { LinkPlugin } from "@lexical/react/LexicalLinkPlugin"
import { ListPlugin } from "@lexical/react/LexicalListPlugin"
import { OnChangePlugin } from "@lexical/react/LexicalOnChangePlugin"
import { RichTextPlugin } from "@lexical/react/LexicalRichTextPlugin"
import { TablePlugin } from "@lexical/react/LexicalTablePlugin"
import * as stylex from "@stylexjs/stylex"
import { type EditorState, type SerializedEditorState } from "lexical"
import { useRef, useState, useSyncExternalStore } from "react"

import type { Field, FieldValue, JsonValue, MediaAsset } from "@/types/content"

import { Badge } from "@/components/ui/badge"
import { Box } from "@/components/ui/box"
import { Text } from "@/components/ui/text"
import { useEventCallback } from "@/hooks/use-event-callback"
import { isNumber, isString } from "@/lib/stylex"
import { tokens } from "@/styles/tokens.stylex"

import {
  type ActiveFormatState,
  defaultFormatState,
  extractPlainWords,
  lexicalTheme,
  nodesForPreset,
  readActiveSelectionState,
  serializeInitialEditorState,
} from "./lexical-nodes"
import { LexicalToolbar } from "./lexical-toolbar"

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

function formatPresetLabel(preset: "compact" | "article" | "page"): string {
  if (preset === "compact") return "Compact"

  if (preset === "page") return "Page"

  return "Article"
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

  const [activeFormat, setActiveFormat] =
    useState<ActiveFormatState>(defaultFormatState)

  const initialSerialized = serializeInitialEditorState(value)
  const lastSerializedRef = useRef<string>(initialSerialized ?? "")

  const [initialConfig] = useState(() => ({
    namespace: `halo-rt-${field.id}`,
    editable: !preview,
    theme: lexicalTheme,
    nodes: nodesForPreset(preset),
    editorState: initialSerialized,
    onError: onLexicalError,
  }))

  const handleEditorChange = useEventCallback((editorState: EditorState) => {
    setActiveFormat(readActiveSelectionState(editorState))

    if (preview || !onChange) return

    const serialized = editorState.toJSON()
    const encoded = JSON.stringify(serialized)

    if (encoded === lastSerializedRef.current) return

    lastSerializedRef.current = encoded
    const nextValue = normalizeJsonTree(serialized)

    setWordCount(extractPlainWords(nextValue))
    onChange(nextValue)
  })

  if (!hydrated) {
    return (
      <Box render={<div id={controlId} {...stylex.props(styles.fallback)} />}>
        <Text size="small" tone="muted">
          Rich text editor ({formatPresetLabel(preset)}) — {wordCount}{" "}
          {wordCount === 1 ? "word" : "words"}.
        </Text>
      </Box>
    )
  }

  return (
    <Box
      render={
        <div
          data-halo-rt-shell=""
          {...stylex.props(styles.shell, preview && styles.readonlyShell)}
        />
      }
    >
      <LexicalComposer initialConfig={initialConfig}>
        {!preview && (
          <LexicalToolbar
            activeFormat={activeFormat}
            mediaAssets={mediaAssets}
            preset={preset}
          />
        )}
        <Box render={<div {...stylex.props(styles.canvas)} />}>
          <RichTextPlugin
            contentEditable={
              <ContentEditable
                id={controlId}
                aria-label={field.label || "Rich text editor"}
                aria-describedby={describedBy}
                aria-placeholder="Start writing..."
                placeholder={
                  <Box render={<div {...stylex.props(styles.placeholder)} />}>
                    Start writing...
                  </Box>
                }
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
        {preset === "page" && <HorizontalRulePlugin />}
        <OnChangePlugin onChange={handleEditorChange} />
      </LexicalComposer>
      <Box render={<div {...stylex.props(styles.footer)} />}>
        <Badge variant="secondary">{formatPresetLabel(preset)}</Badge>
        <Box render={<span {...stylex.props(styles.count)} />}>
          {wordCount} {wordCount === 1 ? "word" : "words"}
        </Box>
      </Box>
    </Box>
  )
}

const styles = stylex.create({
  shell: {
    backgroundColor: tokens["--control-background"],
    borderColor: tokens["--card-border"],
    borderRadius: tokens["--radius"],
    borderStyle: "solid",
    borderWidth: 1,
    boxShadow: tokens["--shadow-sm"],
    overflow: "hidden",
  },
  readonlyShell: {
    backgroundColor: tokens["--muted"],
  },
  fallback: {
    backgroundColor: tokens["--control-background"],
    borderColor: tokens["--card-border"],
    borderRadius: tokens["--radius"],
    borderStyle: "solid",
    borderWidth: 1,
    padding: "1rem",
    minBlockSize: "10rem",
  },
  canvas: {
    position: "relative",
    paddingBlock: `calc(${tokens["--spacing"]} * 4)`,
    paddingInline: "clamp(1rem, 2.5vw, 1.5rem)",
  },
  editable: {
    minBlockSize: "13rem",
    maxInlineSize: "68ch",
    outline: "none",
    color: tokens["--foreground"],
    fontFamily: tokens["--font-sans"],
    fontSize: "0.9375rem",
    lineHeight: 1.7,
    overflowWrap: "anywhere",
  },
  placeholder: {
    position: "absolute",
    insetBlockStart: `calc(${tokens["--spacing"]} * 4)`,
    insetInlineStart: "clamp(1rem, 2.5vw, 1.5rem)",
    color: tokens["--muted-foreground"],
    fontSize: "0.9375rem",
    lineHeight: 1.7,
    pointerEvents: "none",
    userSelect: "none",
  },
  footer: {
    display: "flex",
    alignItems: "center",
    justifyContent: "space-between",
    gap: `calc(${tokens["--spacing"]} * 3)`,
    backgroundColor: tokens["--muted"],
    borderBlockStartColor: tokens["--border"],
    borderBlockStartStyle: "solid",
    borderBlockStartWidth: 1,
    paddingBlock: `calc(${tokens["--spacing"]} * 1.5)`,
    paddingInline: `calc(${tokens["--spacing"]} * 3)`,
  },
  count: {
    color: tokens["--muted-foreground"],
    fontSize: "0.75rem",
    fontVariantNumeric: "tabular-nums",
  },
})
