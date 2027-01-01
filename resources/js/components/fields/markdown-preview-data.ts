type MarkdownPart = string | { label: string; href: string }

export function markdownLines(source: string) {
  return source.split("\n").map((line) => {
    const match = /^(#{1,6})\s+(.+)$/.exec(line)
    const heading = match ? match[1].length : 0
    const text = match ? match[2] : line
    const parts: MarkdownPart[] = []
    let start = 0

    for (const link of text.matchAll(/\[([^\][\n]+)\]\(([^\s()]*)\)/g)) {
      const href = link[2]

      if (!/^(https?:\/\/|mailto:|\/(?![/\\])|#)/i.test(href)) continue

      if (link.index > start) parts.push(text.slice(start, link.index))
      parts.push({ label: link[1], href })
      start = link.index + link[0].length
    }

    if (start < text.length || parts.length === 0) parts.push(text.slice(start))

    return { heading, parts }
  })
}
