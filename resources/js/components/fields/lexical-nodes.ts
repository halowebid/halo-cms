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
import { $getSelection, $isRangeSelection, DecoratorNode } from "lexical"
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

export interface ActiveFormatState {
  bold: boolean
  italic: boolean
  underline: boolean
  strikethrough: boolean
  code: boolean
  isLink: boolean
  blockType: BlockType
}

export const defaultFormatState: ActiveFormatState = {
  bold: false,
  italic: false,
  underline: false,
  strikethrough: false,
  code: false,
  isLink: false,
  blockType: "paragraph",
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

export function createImageNode(
  assetId: string,
  alt: string,
  caption = "",
): ImageNode {
  return new ImageNode(assetId, alt, caption)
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
]

export const pageNodes: Klass<LexicalNode>[] = [
  ...articleNodes,
  HorizontalRuleNode,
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
    }
  })

  return state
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
