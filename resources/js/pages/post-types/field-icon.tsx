import type { ReactNode } from "react"

import * as stylex from "@stylexjs/stylex"
import {
  Link2Icon,
  ImageIcon,
  MapPinIcon,
  TypeIcon,
  AlignLeftIcon,
  FileTextIcon,
  LockIcon,
  MailIcon,
  LinkIcon,
  RouteIcon,
  HashIcon,
  PiIcon,
  BanknoteIcon,
  RulerIcon,
  CalendarIcon,
  ClockIcon,
  CalendarClockIcon,
  ToggleLeftIcon,
  ListFilterIcon,
  ListChecksIcon,
  CircleDotIcon,
  ListTodoIcon,
  PaletteIcon,
  FolderIcon,
  RepeatIcon,
  LayoutGridIcon,
  BracesIcon,
  CalculatorIcon,
  MoveHorizontalIcon,
  GitForkIcon,
  GitMergeIcon,
  NetworkIcon,
} from "lucide-react"

import type { FieldKind, FieldConstraints } from "@/types/content"

import { Box } from "@/components/ui/box"

const icons = {
  relation: Link2Icon,
  media: ImageIcon,
  map: MapPinIcon,
  text: TypeIcon,
  textarea: AlignLeftIcon,
  markdown: FileTextIcon,
  richtext: FileTextIcon,
  email: MailIcon,
  password: LockIcon,
  url: LinkIcon,
  slug: RouteIcon,
  integer: HashIcon,
  bigint: HashIcon,
  decimal: PiIcon,
  float: PiIcon,
  money: BanknoteIcon,
  measurement: RulerIcon,
  date: CalendarIcon,
  time: ClockIcon,
  datetime: CalendarClockIcon,
  boolean: ToggleLeftIcon,
  select: ListFilterIcon,
  multiselect: ListChecksIcon,
  radio: CircleDotIcon,
  checkbox_group: ListTodoIcon,
  color: PaletteIcon,
  group: FolderIcon,
  repeater: RepeatIcon,
  flexible: LayoutGridIcon,
  json: BracesIcon,
  computed: CalculatorIcon,
} satisfies Record<FieldKind, typeof TypeIcon>

export function FieldIcon({
  kind,
  constraints,
}: {
  kind: FieldKind
  constraints?: FieldConstraints
}) {
  if (kind === "relation" && constraints?.inverseCardinality) {
    const Icon =
      constraints.cardinality === "many"
        ? constraints.inverseCardinality === "many"
          ? NetworkIcon
          : GitForkIcon
        : constraints.inverseCardinality === "many"
          ? GitMergeIcon
          : MoveHorizontalIcon

    return <Icon size={16} aria-hidden />
  }

  const Icon = icons[kind]

  return <Icon size={16} aria-hidden />
}

const styles = stylex.create({
  label: {
    display: "inline-flex",
    alignItems: "center",
    gap: "0.375rem",
    verticalAlign: "middle",
  },
})

export function IconLabel({ children }: { children: ReactNode }) {
  return <Box render={<span {...stylex.props(styles.label)} />}>{children}</Box>
}
