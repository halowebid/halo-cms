import { useState } from "react"

import { Label } from "@/components/ui/label"
import {
  Select,
  SelectItem,
  SelectPopup,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"

const languageCodes =
  `aa ab ae af ak am an ar as av ay az ba be bg bh bi bm bn bo br bs ca ce ch co cr cs cu cv cy da de dv dz ee el en eo es et eu fa ff fi fj fo fr fy ga gd gl gn gu gv ha he hi ho hr ht hu hy hz ia id ie ig ii ik io is it iu ja jv ka kg ki kj kk kl km kn ko kr ks ku kv kw ky la lb lg li ln lo lt lu lv mg mh mi mk ml mn mr ms mt my na nb nd ne ng nl nn no nr nv ny oc oj om or os pa pi pl ps pt qu rm rn ro ru rw sa sc sd se sg si sk sl sm sn so sq sr ss st su sv sw ta te tg th ti tk tl tn to tr ts tt tw ty ug uk ur uz ve vi vo wa wo xh yi yo za zh zu`.split(
    " ",
  )

const names = new Intl.DisplayNames(["en"], { type: "language" })

const languages = languageCodes
  .map((value) => ({ label: `${names.of(value) ?? value} (${value})`, value }))
  .sort((a, b) => a.label.localeCompare(b.label, "en"))

const timezones = ["UTC", ...Intl.supportedValuesOf("timeZone")].map(
  (value) => ({ label: value.replaceAll("_", " "), value }),
)

interface SiteLocaleFieldsProps {
  language: string
  timezone: string
  languageError?: string
  timezoneError?: string
}

interface LocaleFieldProps {
  name: string
  label: string
  value: string
  error?: string
  items: { label: string; value: string }[]
}

export function LocaleField({
  name,
  label,
  value,
  error,
  items,
}: LocaleFieldProps) {
  const [options] = useState(() =>
    items.some((item) => item.value === value)
      ? items
      : [{ label: value, value }, ...items],
  )

  return (
    <Stack>
      <Label htmlFor={name}>{label}</Label>
      <Select defaultValue={value} items={options} name={name} required>
        <SelectTrigger
          aria-describedby={error ? `${name}-error` : undefined}
          aria-invalid={error ? true : undefined}
          id={name}
        >
          <SelectValue />
        </SelectTrigger>
        <SelectPopup>
          {options.map((item) => (
            <SelectItem key={item.value} value={item.value}>
              {item.label}
            </SelectItem>
          ))}
        </SelectPopup>
      </Select>
      {error && (
        <Text id={`${name}-error`} role="alert" tone="destructive">
          {error}
        </Text>
      )}
    </Stack>
  )
}

export function SiteLocaleFields({
  language,
  timezone,
  languageError,
  timezoneError,
}: SiteLocaleFieldsProps) {
  return (
    <>
      <LocaleField
        error={languageError}
        items={languages}
        label="Site language"
        name="site_language"
        value={language}
      />
      <LocaleField
        error={timezoneError}
        items={timezones}
        label="Site time zone"
        name="site_timezone"
        value={timezone}
      />
    </>
  )
}
