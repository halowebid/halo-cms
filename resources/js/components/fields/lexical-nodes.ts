import type {
  DOMConversionMap,
  DOMExportOutput,
  EditorConfig,
  EditorState,
  EditorThemeClasses,
  Klass,
  LexicalNode,
  NodeKey,
  SerializedLexicalNode,
  Spread,
} from "lexical"
import type { ReactElement } from "react"

import { $isCodeNode, CodeHighlightNode, CodeNode } from "@lexical/code"
import { $isLinkNode, LinkNode } from "@lexical/link"
import { $isListNode, ListItemNode, ListNode } from "@lexical/list"
import { HorizontalRuleNode } from "@lexical/react/LexicalHorizontalRuleNode"
import {
  $isHeadingNode,
  $isQuoteNode,
  HeadingNode,
  QuoteNode,
} from "@lexical/rich-text"
import { TableCellNode, TableNode, TableRowNode } from "@lexical/table"
import {
  $getSelection,
  $isParagraphNode,
  $isRangeSelection,
  DecoratorNode,
} from "lexical"
import { createElement } from "react"

import type { FieldValue } from "@/types/content"

import { isString } from "@/lib/stylex"

export type BlockType =
  | "paragraph"
  | "h2"
  | "h3"
  | "quote"
  | "code"
  | "ul"
  | "ol"

export type CalloutIntent = "note" | "tip" | "warning" | "important"

export type EmbedProvider = "youtube" | "vimeo"

export interface ActiveFormatState {
  bold: boolean
  italic: boolean
  underline: boolean
  strikethrough: boolean
  code: boolean
  isLink: boolean
  blockType: BlockType
  selectionCompatible: boolean
  singleBlock: boolean
  language?: string
}

export interface SlashTriggerState {
  open: boolean
  query: string
}

export const defaultFormatState: ActiveFormatState = {
  bold: false,
  italic: false,
  underline: false,
  strikethrough: false,
  code: false,
  isLink: false,
  blockType: "paragraph",
  selectionCompatible: false,
  singleBlock: false,
}

export const closedSlashState: SlashTriggerState = {
  open: false,
  query: "",
}

export const lexicalTheme: EditorThemeClasses = {
  paragraph: "halo-rt-p",
  heading: {
    h1: "halo-rt-h1",
    h2: "halo-rt-h2",
    h3: "halo-rt-h3",
    h4: "halo-rt-h4",
    h5: "halo-rt-h5",
    h6: "halo-rt-h6",
  },
  quote: "halo-rt-quote",
  list: {
    ul: "halo-rt-ul",
    ol: "halo-rt-ol",
    listitem: "halo-rt-li",
    nested: {
      listitem: "halo-rt-nested-li",
    },
  },
  code: "halo-rt-code",
  link: "halo-rt-link",
  table: "halo-rt-table",
  tableCell: "halo-rt-td",
  tableCellHeader: "halo-rt-th",
  hr: "halo-rt-hr",
  text: {
    bold: "halo-rt-text-bold",
    italic: "halo-rt-text-italic",
    underline: "halo-rt-text-underline",
    strikethrough: "halo-rt-text-strikethrough",
    underlineStrikethrough: "halo-rt-text-underline-strikethrough",
    code: "halo-rt-text-code",
  },
}

export type SerializedImageNode = Spread<
  {
    assetId: string
    alt: string
    caption: string
  },
  SerializedLexicalNode
>

export class ImageNode extends DecoratorNode<ReactElement> {
  __assetId: string
  __alt: string
  __caption: string

  static getType(): string {
    return "image"
  }

  static clone(node: ImageNode): ImageNode {
    return new ImageNode(node.__assetId, node.__alt, node.__caption, node.__key)
  }

  static importJSON(serializedNode: SerializedImageNode): ImageNode {
    return new ImageNode(
      serializedNode.assetId,
      serializedNode.alt,
      serializedNode.caption,
    )
  }

  static importDOM(): DOMConversionMap | null {
    return null
  }

  constructor(assetId: string, alt = "", caption = "", key?: NodeKey) {
    super(key)
    this.__assetId = assetId
    this.__alt = alt
    this.__caption = caption
  }

  isInline(): false {
    return false
  }

  exportJSON(): SerializedImageNode {
    return {
      type: "image",
      version: 1,
      assetId: this.__assetId,
      alt: this.__alt,
      caption: this.__caption,
    }
  }

  exportDOM(): DOMExportOutput {
    const img = document.createElement("img")

    img.setAttribute("src", `/dashboard/media/assets/${this.__assetId}/file`)
    img.setAttribute("alt", this.__alt)

    return { element: img }
  }

  createDOM(_config: EditorConfig): HTMLElement {
    const figure = document.createElement("figure")

    figure.className = "halo-rt-figure"

    return figure
  }

  updateDOM(): false {
    return false
  }

  decorate(): ReactElement {
    const src = `/dashboard/media/assets/${this.__assetId}/file`

    const img = createElement("img", {
      src,
      alt: this.__alt,
      className: "halo-rt-img",
    })

    if (this.__caption.length > 0) {
      return createElement(
        "span",
        null,
        img,
        createElement(
          "figcaption",
          { className: "halo-rt-figcaption" },
          this.__caption,
        ),
      )
    }

    return img
  }
}

export interface SerializedCalloutParagraph {
  type: "paragraph"
  version: 1
  children: { type: "text"; version: 1; text: string }[]
}

export type SerializedCalloutNode = Spread<
  {
    intent: CalloutIntent
    title: string
    children: SerializedCalloutParagraph[]
  },
  SerializedLexicalNode
>

function extractCalloutBody(
  children: SerializedCalloutParagraph[] | undefined,
): string {
  if (!Array.isArray(children) || children.length === 0) return ""

  return children
    .map((p) =>
      Array.isArray(p.children) ? p.children.map((t) => t.text).join("") : "",
    )
    .join(" ")
    .trim()
}

export class CalloutNode extends DecoratorNode<ReactElement> {
  __intent: CalloutIntent
  __title: string
  __body: string

  static getType(): string {
    return "callout"
  }

  static clone(node: CalloutNode): CalloutNode {
    return new CalloutNode(node.__intent, node.__title, node.__body, node.__key)
  }

  static importJSON(serializedNode: SerializedCalloutNode): CalloutNode {
    return new CalloutNode(
      serializedNode.intent,
      serializedNode.title,
      extractCalloutBody(serializedNode.children),
    )
  }

  static importDOM(): DOMConversionMap | null {
    return null
  }

  constructor(intent: CalloutIntent, title = "", body = "", key?: NodeKey) {
    super(key)
    this.__intent = intent
    this.__title = title
    this.__body = body
  }

  isInline(): false {
    return false
  }

  exportJSON(): SerializedCalloutNode {
    return {
      type: "callout",
      version: 1,
      intent: this.__intent,
      title: this.__title,
      children: [
        {
          type: "paragraph",
          version: 1,
          children: [{ type: "text", version: 1, text: this.__body }],
        },
      ],
    }
  }

  createDOM(_config: EditorConfig): HTMLElement {
    const aside = document.createElement("aside")

    aside.className = "halo-rt-callout"
    aside.setAttribute("data-intent", this.__intent)

    return aside
  }

  updateDOM(): false {
    return false
  }

  decorate(): ReactElement {
    const heading =
      this.__title.length > 0
        ? this.__title
        : this.__intent.charAt(0).toUpperCase() + this.__intent.slice(1)

    return createElement(
      "div",
      { className: "halo-rt-callout-body" },
      createElement("strong", { className: "halo-rt-callout-title" }, heading),
      createElement("p", { className: "halo-rt-callout-text" }, this.__body),
    )
  }
}

export type SerializedFootnoteNode = Spread<
  {
    noteId: string
    noteText: string
  },
  SerializedLexicalNode
>

export class FootnoteNode extends DecoratorNode<ReactElement> {
  __noteId: string
  __noteText: string

  static getType(): string {
    return "footnote"
  }

  static clone(node: FootnoteNode): FootnoteNode {
    return new FootnoteNode(node.__noteId, node.__noteText, node.__key)
  }

  static importJSON(serializedNode: SerializedFootnoteNode): FootnoteNode {
    return new FootnoteNode(serializedNode.noteId, serializedNode.noteText)
  }

  static importDOM(): DOMConversionMap | null {
    return null
  }

  constructor(noteId: string, noteText: string, key?: NodeKey) {
    super(key)
    this.__noteId = noteId
    this.__noteText = noteText
  }

  isInline(): true {
    return true
  }

  exportJSON(): SerializedFootnoteNode {
    return {
      type: "footnote",
      version: 1,
      noteId: this.__noteId,
      noteText: this.__noteText,
    }
  }

  createDOM(_config: EditorConfig): HTMLElement {
    const sup = document.createElement("sup")

    sup.className = "halo-rt-footnote"

    return sup
  }

  updateDOM(): false {
    return false
  }

  decorate(): ReactElement {
    return createElement(
      "span",
      { title: this.__noteText },
      `[${this.__noteId}]`,
    )
  }
}

export type SerializedTOCNode = Spread<
  {
    scope: "page" | "section"
    maxDepth: number
  },
  SerializedLexicalNode
>

export class TOCNode extends DecoratorNode<ReactElement> {
  __scope: "page" | "section"
  __maxDepth: number

  static getType(): string {
    return "toc"
  }

  static clone(node: TOCNode): TOCNode {
    return new TOCNode(node.__scope, node.__maxDepth, node.__key)
  }

  static importJSON(serializedNode: SerializedTOCNode): TOCNode {
    return new TOCNode(
      serializedNode.scope === "section" ? "section" : "page",
      serializedNode.maxDepth || 4,
    )
  }

  static importDOM(): DOMConversionMap | null {
    return null
  }

  constructor(scope: "page" | "section" = "page", maxDepth = 4, key?: NodeKey) {
    super(key)
    this.__scope = scope
    this.__maxDepth = maxDepth
  }

  isInline(): false {
    return false
  }

  exportJSON(): SerializedTOCNode {
    return {
      type: "toc",
      version: 1,
      scope: this.__scope,
      maxDepth: this.__maxDepth,
    }
  }

  createDOM(_config: EditorConfig): HTMLElement {
    const nav = document.createElement("nav")

    nav.className = "halo-rt-toc"
    nav.setAttribute("aria-label", "Table of contents")

    return nav
  }

  updateDOM(): false {
    return false
  }

  decorate(): ReactElement {
    return createElement(
      "span",
      null,
      `Table of contents (${this.__scope}, up to H${this.__maxDepth})`,
    )
  }
}

export type SerializedEmbedNode = Spread<
  {
    provider: EmbedProvider
    embedId: string
    title: string
    startSeconds: number
  },
  SerializedLexicalNode
>

export class EmbedNode extends DecoratorNode<ReactElement> {
  __provider: EmbedProvider
  __embedId: string
  __title: string
  __startSeconds: number

  static getType(): string {
    return "embed"
  }

  static clone(node: EmbedNode): EmbedNode {
    return new EmbedNode(
      node.__provider,
      node.__embedId,
      node.__title,
      node.__startSeconds,
      node.__key,
    )
  }

  static importJSON(serializedNode: SerializedEmbedNode): EmbedNode {
    return new EmbedNode(
      serializedNode.provider === "vimeo" ? "vimeo" : "youtube",
      serializedNode.embedId,
      serializedNode.title,
      serializedNode.startSeconds || 0,
    )
  }

  static importDOM(): DOMConversionMap | null {
    return null
  }

  constructor(
    provider: EmbedProvider,
    embedId: string,
    title = "",
    startSeconds = 0,
    key?: NodeKey,
  ) {
    super(key)
    this.__provider = provider
    this.__embedId = embedId
    this.__title = title
    this.__startSeconds = startSeconds
  }

  isInline(): false {
    return false
  }

  exportJSON(): SerializedEmbedNode {
    return {
      type: "embed",
      version: 1,
      provider: this.__provider,
      embedId: this.__embedId,
      title: this.__title,
      startSeconds: this.__startSeconds,
    }
  }

  createDOM(_config: EditorConfig): HTMLElement {
    const figure = document.createElement("figure")

    figure.className = "halo-rt-embed"
    figure.setAttribute("data-embed-provider", this.__provider)

    return figure
  }

  updateDOM(): false {
    return false
  }

  decorate(): ReactElement {
    const label =
      this.__title.length > 0
        ? this.__title
        : `${this.__provider.toUpperCase()} video (${this.__embedId})`

    return createElement(
      "div",
      null,
      createElement("strong", null, label),
      createElement(
        "span",
        { className: "halo-rt-embed-meta" },
        ` — ${this.__provider} consent placeholder`,
      ),
    )
  }
}

export type SerializedSyncedBlockNode = Spread<
  {
    blockId: string
    pinnedRevision: string
  },
  SerializedLexicalNode
>

export class SyncedBlockNode extends DecoratorNode<ReactElement> {
  __blockId: string
  __pinnedRevision: string

  static getType(): string {
    return "syncedblock"
  }

  static clone(node: SyncedBlockNode): SyncedBlockNode {
    return new SyncedBlockNode(
      node.__blockId,
      node.__pinnedRevision,
      node.__key,
    )
  }

  static importJSON(
    serializedNode: SerializedSyncedBlockNode,
  ): SyncedBlockNode {
    return new SyncedBlockNode(
      serializedNode.blockId,
      serializedNode.pinnedRevision,
    )
  }

  static importDOM(): DOMConversionMap | null {
    return null
  }

  constructor(blockId: string, pinnedRevision = "", key?: NodeKey) {
    super(key)
    this.__blockId = blockId
    this.__pinnedRevision = pinnedRevision
  }

  isInline(): false {
    return false
  }

  exportJSON(): SerializedSyncedBlockNode {
    return {
      type: "syncedblock",
      version: 1,
      blockId: this.__blockId,
      pinnedRevision: this.__pinnedRevision,
    }
  }

  createDOM(_config: EditorConfig): HTMLElement {
    const div = document.createElement("div")

    div.className = "halo-rt-synced"

    return div
  }

  updateDOM(): false {
    return false
  }

  decorate(): ReactElement {
    return createElement(
      "span",
      null,
      `Synchronized block ${this.__blockId}${this.__pinnedRevision ? ` (rev ${this.__pinnedRevision})` : ""}`,
    )
  }
}

export function createImageNode(
  assetId: string,
  alt: string,
  caption = "",
): ImageNode {
  return new ImageNode(assetId, alt, caption)
}

export function createCalloutNode(
  intent: CalloutIntent,
  title: string,
  body: string,
): CalloutNode {
  return new CalloutNode(intent, title, body)
}

export function createFootnoteNode(
  noteId: string,
  noteText: string,
): FootnoteNode {
  return new FootnoteNode(noteId, noteText)
}

export function createTOCNode(
  scope: "page" | "section" = "page",
  maxDepth = 4,
): TOCNode {
  return new TOCNode(scope, maxDepth)
}

export function createEmbedNode(
  provider: EmbedProvider,
  embedId: string,
  title: string,
  startSeconds = 0,
): EmbedNode {
  return new EmbedNode(provider, embedId, title, startSeconds)
}

export function createSyncedBlockNode(
  blockId: string,
  pinnedRevision = "",
): SyncedBlockNode {
  return new SyncedBlockNode(blockId, pinnedRevision)
}

const youtubeIdRegex = /^[A-Za-z0-9_-]{11}$/

const vimeoIdRegex = /^[0-9]{4,16}$/

export function validBlockLink(url: string) {
  if (
    !url ||
    new TextEncoder().encode(url).length > 2048 ||
    /[\\\r\n\t]/.test(url) ||
    url.includes("\0")
  )
    return false

  if (url.startsWith("#") || url.startsWith("/")) return !url.startsWith("//")

  if (!/^(?:https?:\/\/[^/]|mailto:[^/]|tel:[^/])/i.test(url)) return false

  return URL.canParse(url)
}

export function parseEmbedURL(raw: string): {
  provider: EmbedProvider
  embedId: string
  startSeconds: number
} | null {
  try {
    const parsed = new URL(raw.trim())

    if (parsed.protocol !== "https:" && parsed.protocol !== "http:") {
      return null
    }

    const host = parsed.hostname.toLowerCase()

    if (
      host === "youtube.com" ||
      host === "www.youtube.com" ||
      host === "m.youtube.com" ||
      host === "youtube-nocookie.com" ||
      host === "www.youtube-nocookie.com"
    ) {
      let id = parsed.searchParams.get("v") ?? ""

      if (id.length === 0 && parsed.pathname.startsWith("/embed/")) {
        id = parsed.pathname.slice("/embed/".length).split("/")[0] ?? ""
      }

      if (id.length === 0 && parsed.pathname.startsWith("/shorts/")) {
        id = parsed.pathname.slice("/shorts/".length).split("/")[0] ?? ""
      }

      if (!youtubeIdRegex.test(id)) return null

      const startRaw =
        parsed.searchParams.get("t") ?? parsed.searchParams.get("start") ?? ""

      const parsedStart = Number.parseInt(startRaw.replace(/s$/i, ""), 10)

      const startSeconds =
        Number.isFinite(parsedStart) && parsedStart > 0 ? parsedStart : 0

      return { provider: "youtube", embedId: id, startSeconds }
    }

    if (host === "youtu.be") {
      const id = parsed.pathname.replace(/^\/+/, "").split("/")[0] ?? ""

      if (!youtubeIdRegex.test(id)) return null

      const startRaw = parsed.searchParams.get("t") ?? ""
      const parsedStart = Number.parseInt(startRaw.replace(/s$/i, ""), 10)

      const startSeconds =
        Number.isFinite(parsedStart) && parsedStart > 0 ? parsedStart : 0

      return { provider: "youtube", embedId: id, startSeconds }
    }

    if (
      host === "vimeo.com" ||
      host === "www.vimeo.com" ||
      host === "player.vimeo.com"
    ) {
      const cleaned = parsed.pathname
        .replace(/^\/+/, "")
        .replace(/^video\//, "")

      const id = cleaned.split("/")[0] ?? ""

      if (!vimeoIdRegex.test(id)) return null

      return { provider: "vimeo", embedId: id, startSeconds: 0 }
    }

    return null
  } catch {
    return null
  }
}

export const compactNodes: Klass<LexicalNode>[] = [LinkNode]

export const articleNodes: Klass<LexicalNode>[] = [
  HeadingNode,
  QuoteNode,
  ListNode,
  ListItemNode,
  LinkNode,
  CodeNode,
  CodeHighlightNode,
  TableNode,
  TableRowNode,
  TableCellNode,
  ImageNode,
  CalloutNode,
  FootnoteNode,
  TOCNode,
]

export const pageNodes: Klass<LexicalNode>[] = [
  ...articleNodes,
  HorizontalRuleNode,
  EmbedNode,
  SyncedBlockNode,
]

export function nodesForPreset(
  preset: "compact" | "article" | "page",
): Klass<LexicalNode>[] {
  if (preset === "compact") return compactNodes

  if (preset === "page") return pageNodes

  return articleNodes
}

export function serializeInitialEditorState(
  value: FieldValue | undefined,
): string | undefined {
  if (!(value instanceof Object) || Array.isArray(value)) return undefined

  if (!("root" in value)) return undefined

  return JSON.stringify(value)
}

export function $hasCompatibleSelection() {
  const selection = $getSelection()

  if (!$isRangeSelection(selection)) return false
  const anchor = selection.anchor.getNode().getTopLevelElement()
  const focus = selection.focus.getNode().getTopLevelElement()

  return anchor !== null && anchor.is(focus) && !$isCodeNode(anchor)
}

export function readActiveSelectionState(
  editorState: EditorState,
): ActiveFormatState {
  let state = defaultFormatState

  editorState.read(() => {
    const selection = $getSelection()

    if (!$isRangeSelection(selection)) return

    const anchorNode = selection.anchor.getNode()
    const parent = anchorNode.getParent()

    const topElement =
      anchorNode.getKey() === "root"
        ? anchorNode
        : anchorNode.getTopLevelElementOrThrow()

    let blockType: BlockType = "paragraph"

    if ($isHeadingNode(topElement)) {
      const tag = topElement.getTag()

      blockType = tag === "h3" ? "h3" : "h2"
    } else if ($isQuoteNode(topElement)) {
      blockType = "quote"
    } else if ($isCodeNode(topElement)) {
      blockType = "code"
    } else if ($isListNode(topElement)) {
      blockType = topElement.getListType() === "number" ? "ol" : "ul"
    }

    state = {
      bold: selection.hasFormat("bold"),
      italic: selection.hasFormat("italic"),
      underline: selection.hasFormat("underline"),
      strikethrough: selection.hasFormat("strikethrough"),
      code: selection.hasFormat("code"),
      isLink: $isLinkNode(anchorNode) || $isLinkNode(parent),
      blockType,
      selectionCompatible: $hasCompatibleSelection(),
      singleBlock: topElement.is(
        selection.focus.getNode().getTopLevelElement(),
      ),
      language: $isCodeNode(topElement)
        ? (topElement.getLanguage() ?? undefined)
        : undefined,
    }
  })

  return state
}

// Opens only at the start of a paragraph (or after leading whitespace), never inside code or mid-word.
export function readSlashTrigger(editorState: EditorState): SlashTriggerState {
  let trigger = closedSlashState

  editorState.read(() => {
    const selection = $getSelection()

    if (!$isRangeSelection(selection) || !selection.isCollapsed()) return

    const anchorNode = selection.anchor.getNode()

    const topElement =
      anchorNode.getKey() === "root"
        ? anchorNode
        : anchorNode.getTopLevelElementOrThrow()

    if (!$isParagraphNode(topElement)) return

    const rawText = topElement.getTextContent()
    const match = /^\s*\/([a-z0-9-]{0,24})$/i.exec(rawText)

    if (!match) return

    trigger = { open: true, query: (match[1] ?? "").toLowerCase() }
  })

  return trigger
}

export function extractPlainWords(value: FieldValue | undefined): number {
  if (!(value instanceof Object) || Array.isArray(value)) return 0

  const stack: FieldValue[] = [value]
  let words = 0

  while (stack.length > 0) {
    const current = stack.pop()

    if (!current || !(current instanceof Object)) continue

    if (Array.isArray(current)) {
      for (const item of current) stack.push(item)

      continue
    }

    const text = current.text

    if (isString(text)) {
      const trimmed = text.trim()

      if (trimmed.length > 0) words += trimmed.split(/\s+/).length
    }

    const children = current.children

    if (Array.isArray(children)) {
      for (const child of children) stack.push(child)
    }

    if ("root" in current && current.root !== undefined) {
      stack.push(current.root)
    }
  }

  return words
}
