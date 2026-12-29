import type { ReactNode } from "react"

import * as stylex from "@stylexjs/stylex"

import type {
  FieldValue,
  RenderedDocument,
  RenderedField,
} from "@/types/content"

import { Badge } from "@/components/ui/badge"
import { Box } from "@/components/ui/box"
import { Heading } from "@/components/ui/heading"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"
import { isNumber, isString } from "@/lib/stylex"
import { tokens } from "@/styles/tokens.stylex"

interface RichTextNode {
  type: string
  text?: string
  format?: number
  tag?: string
  listType?: string
  url?: string
  assetId?: string
  alt?: string
  caption?: string
  headerState?: number
  children?: RichTextNode[]
}

function readRichTextNode(raw: FieldValue | undefined): RichTextNode | null {
  if (!(raw instanceof Object) || Array.isArray(raw)) return null

  if (!isString(raw.type)) return null

  const node: RichTextNode = { type: raw.type }

  if (isString(raw.text)) node.text = raw.text

  if (isNumber(raw.format)) node.format = raw.format

  if (isString(raw.tag)) node.tag = raw.tag

  if (isString(raw.listType)) node.listType = raw.listType

  if (isString(raw.url)) node.url = raw.url

  if (isString(raw.assetId)) node.assetId = raw.assetId

  if (isString(raw.alt)) node.alt = raw.alt

  if (isString(raw.caption)) node.caption = raw.caption

  if (isNumber(raw.headerState)) node.headerState = raw.headerState

  if (Array.isArray(raw.children)) {
    const kids: RichTextNode[] = []

    for (const child of raw.children) {
      const parsed = readRichTextNode(child)

      if (parsed) kids.push(parsed)
    }

    node.children = kids
  }

  return node
}

function isSafeLink(raw?: string): boolean {
  if (!raw) return false
  const trimmed = raw.trim()

  if (trimmed.startsWith("/") && !trimmed.startsWith("//")) return true

  if (trimmed.startsWith("#")) return true

  return (
    trimmed.startsWith("https://") ||
    trimmed.startsWith("http://") ||
    trimmed.startsWith("mailto:")
  )
}

function renderFormattedText(text: string, format: number): ReactNode {
  let content: ReactNode = text

  if ((format & 16) !== 0)
    content = <code className="halo-rt-text-code">{content}</code>

  if ((format & 1) !== 0)
    content = <strong className="halo-rt-text-bold">{content}</strong>

  if ((format & 2) !== 0) {
    content = (
      <Box render={<em className="halo-rt-text-italic" />}>{content}</Box>
    )
  }

  if ((format & 8) !== 0)
    content = <u className="halo-rt-text-underline">{content}</u>

  if ((format & 4) !== 0)
    content = <s className="halo-rt-text-strikethrough">{content}</s>

  return content
}

function renderHeadingTag(
  tag: string | undefined,
  children: ReactNode,
  key: string,
): ReactNode {
  const resolved = tag ?? "h2"

  if (resolved === "h1") {
    return (
      <Heading key={key} render={<h1>{children}</h1>} className="halo-rt-h1" />
    )
  }

  if (resolved === "h3") {
    return (
      <Heading key={key} render={<h3>{children}</h3>} className="halo-rt-h3" />
    )
  }

  if (resolved === "h4") {
    return (
      <Heading key={key} render={<h4>{children}</h4>} className="halo-rt-h4" />
    )
  }

  if (resolved === "h5") {
    return (
      <Heading key={key} render={<h5>{children}</h5>} className="halo-rt-h5" />
    )
  }

  if (resolved === "h6") {
    return (
      <Heading key={key} render={<h6>{children}</h6>} className="halo-rt-h6" />
    )
  }

  return (
    <Heading key={key} render={<h2>{children}</h2>} className="halo-rt-h2" />
  )
}

function renderRichTextNode(node: RichTextNode, path: string): ReactNode {
  const kids = (node.children ?? []).map((child, idx) =>
    renderRichTextNode(child, `${path}-${child.type}-${idx}`),
  )

  switch (node.type) {
    case "paragraph":
      return (
        <Text key={path} className="halo-rt-p">
          {kids}
        </Text>
      )
    case "heading":
      return renderHeadingTag(node.tag, kids, path)
    case "quote":
      return (
        <Box key={path} render={<blockquote className="halo-rt-quote" />}>
          {kids}
        </Box>
      )
    case "list":
      return node.listType === "number" ? (
        <Box key={path} render={<ol className="halo-rt-ol" />}>
          {kids}
        </Box>
      ) : (
        <Box key={path} render={<ul className="halo-rt-ul" />}>
          {kids}
        </Box>
      )
    case "listitem":
      return (
        <Box key={path} render={<li className="halo-rt-li" />}>
          {kids}
        </Box>
      )
    case "code":
      return (
        <Box key={path} render={<pre className="halo-rt-code" />}>
          <code>{kids}</code>
        </Box>
      )
    case "code-highlight":
      return node.text ?? ""
    case "table":
      return (
        <table key={path} className="halo-rt-table">
          <tbody>{kids}</tbody>
        </table>
      )
    case "tablerow":
      return <tr key={path}>{kids}</tr>
    case "tablecell":
      return (node.headerState ?? 0) > 0 ? (
        <th key={path} className="halo-rt-th">
          {kids}
        </th>
      ) : (
        <td key={path} className="halo-rt-td">
          {kids}
        </td>
      )
    case "link":
      return isSafeLink(node.url) ? (
        <a
          key={path}
          className="halo-rt-link"
          href={node.url}
          rel="noopener noreferrer"
        >
          {kids}
        </a>
      ) : (
        <Box key={path} render={<span />}>
          {kids}
        </Box>
      )
    case "image":
      if (!node.assetId) return null

      return (
        <Box key={path} render={<figure className="halo-rt-figure" />}>
          <img
            className="halo-rt-img"
            src={`/dashboard/media/assets/${node.assetId}/file`}
            alt={node.alt ?? ""}
          />
          {node.caption && (
            <Box render={<figcaption className="halo-rt-figcaption" />}>
              {node.caption}
            </Box>
          )}
        </Box>
      )
    case "horizontalrule":
      return <hr key={path} className="halo-rt-hr" />
    case "linebreak":
      return <br key={path} />
    case "text":
      return (
        <Box key={path} render={<span />}>
          {renderFormattedText(node.text ?? "", node.format ?? 0)}
        </Box>
      )
    default:
      return null
  }
}

export function RichTextView({ value }: { value: FieldValue }) {
  if (
    !(value instanceof Object) ||
    Array.isArray(value) ||
    !("root" in value)
  ) {
    return null
  }

  const root = readRichTextNode(value.root)

  if (!root?.children) return null

  return (
    <Box render={<div {...stylex.props(styles.prose)} />}>
      {root.children.map((child, idx) =>
        renderRichTextNode(child, `${child.type}-${idx}`),
      )}
    </Box>
  )
}

export function RenderedFieldBlock({ field }: { field: RenderedField }) {
  if (field.kind === "richtext") {
    return <RichTextView value={field.value} />
  }

  if (isString(field.value)) {
    return <Text>{field.value}</Text>
  }

  if (isNumber(field.value) || field.value === true || field.value === false) {
    return <Text>{`${field.value}`}</Text>
  }

  return (
    <Box render={<pre {...stylex.props(styles.json)} />}>
      {JSON.stringify(field.value, null, 2)}
    </Box>
  )
}

export function RenderedDocumentView({ doc }: { doc: RenderedDocument }) {
  const bodyFields = doc.fields.filter(
    (field) => field.key !== "title" && field.key !== "slug",
  )

  return (
    <Box render={<article {...stylex.props(styles.article)} />}>
      <Stack>
        <Box render={<div {...stylex.props(styles.meta)} />}>
          <Badge variant="secondary">{doc.typeLabel}</Badge>
          {doc.locale && <Badge variant="outline">{doc.locale}</Badge>}
          {doc.isPreview && (
            <Badge variant="outline">Private draft preview</Badge>
          )}
        </Box>
        <Heading render={<h1>{doc.title || "Untitled"}</h1>} />
        {doc.description && <Text tone="muted">{doc.description}</Text>}
        {bodyFields.map((field) => (
          <Stack key={field.key}>
            {field.kind !== "richtext" && (
              <Text size="small" tone="muted" variant="label">
                {field.label}
              </Text>
            )}
            <RenderedFieldBlock field={field} />
          </Stack>
        ))}
      </Stack>
    </Box>
  )
}

const styles = stylex.create({
  article: {
    maxInlineSize: "48rem",
    marginInline: "auto",
  },
  meta: {
    display: "flex",
    flexWrap: "wrap",
    gap: `calc(${tokens["--spacing"]} * 2)`,
  },
  prose: {
    color: tokens["--foreground"],
    fontFamily: tokens["--font-sans"],
    fontSize: "1rem",
    lineHeight: 1.7,
  },
  json: {
    backgroundColor: tokens["--muted"],
    borderColor: tokens["--border"],
    borderRadius: tokens["--radius-sm"],
    borderStyle: "solid",
    borderWidth: 1,
    padding: "0.75rem",
    fontSize: "0.8125rem",
    overflowX: "auto",
  },
})
