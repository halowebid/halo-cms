import type { ChangeEvent } from "react"

import * as stylex from "@stylexjs/stylex"

import type { Field, FieldValue } from "@/types/content"

import { Box } from "@/components/ui/box"
import { Input } from "@/components/ui/input"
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
import { useEventCallback } from "@/hooks/use-event-callback"
import { isNumber, isString } from "@/lib/stylex"
import { tokens } from "@/styles/tokens.stylex"

export interface ExtraInputProps {
  field: Field
  value: FieldValue | undefined
  onChange?: (value: FieldValue) => void
  preview?: boolean
  controlId?: string
  error?: string
  describedBy?: string
}

const commonUnits = ["m", "m2", "cm", "mm", "km", "ft", "sqft", "kg", "g", "lb"]

function readMapCoords(value: FieldValue | undefined) {
  if (value instanceof Object && !Array.isArray(value)) {
    return {
      latitude: isNumber(value.latitude) ? `${value.latitude}` : "",
      longitude: isNumber(value.longitude) ? `${value.longitude}` : "",
      zoom: isNumber(value.zoom) ? `${value.zoom}` : "",
    }
  }

  return { latitude: "", longitude: "", zoom: "" }
}

function readMeasurement(value: FieldValue | undefined, defaultUnit: string) {
  if (
    value instanceof Object &&
    !Array.isArray(value) &&
    isString(value.value) &&
    isString(value.unit)
  ) {
    return { value: value.value, unit: value.unit }
  }

  return { value: "", unit: defaultUnit }
}

function toOptionalNumber(raw: string): number | null {
  if (raw.trim() === "") return null
  const parsed = Number(raw)

  return Number.isFinite(parsed) ? parsed : null
}

function toOptionalInt(raw: string): number | undefined {
  if (raw.trim() === "") return undefined
  const parsed = Number.parseInt(raw, 10)

  return Number.isNaN(parsed) ? undefined : parsed
}

export function ColorFieldInput({
  field,
  value,
  onChange,
  preview,
  controlId,
  error,
  describedBy,
}: ExtraInputProps) {
  const current = isString(value) ? value : ""

  const swatchValue = /^#[0-9a-fA-F]{6}/.test(current)
    ? current.slice(0, 7)
    : "#000000"

  const palette = field.constraints?.palette

  const changeColor = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      onChange?.(event.target.value)
    },
  )

  return (
    <Box render={<div {...stylex.props(styles.colorRow)} />}>
      <input
        type="color"
        aria-label={`${field.label || "Color"} swatch`}
        value={swatchValue}
        disabled={preview}
        onChange={changeColor}
        {...stylex.props(styles.swatch)}
      />
      <Input
        id={controlId}
        type="text"
        placeholder={field.constraints?.allowAlpha ? "#1d4ed8ff" : "#1d4ed8"}
        list={
          palette && palette.length > 0 ? `${controlId}-palette` : undefined
        }
        value={current}
        disabled={preview}
        aria-invalid={error ? true : undefined}
        aria-describedby={describedBy}
        onChange={changeColor}
      />
      {palette && palette.length > 0 && (
        <datalist id={`${controlId}-palette`}>
          {palette.map((hex) => (
            <option key={hex} value={hex}>
              {hex}
            </option>
          ))}
        </datalist>
      )}
    </Box>
  )
}

export function MapFieldInput({
  field,
  value,
  onChange,
  preview,
  controlId,
  error,
  describedBy,
}: ExtraInputProps) {
  const coords = readMapCoords(value)
  const invalid = error ? true : undefined

  function emit(nextLat: string, nextLng: string, nextZoom: string) {
    const lat = toOptionalNumber(nextLat)
    const lng = toOptionalNumber(nextLng)
    const zoom = toOptionalInt(nextZoom)

    if (lat === null && lng === null && zoom === undefined) {
      onChange?.(null)

      return
    }

    if (zoom !== undefined) {
      onChange?.({ latitude: lat, longitude: lng, zoom })
    } else {
      onChange?.({ latitude: lat, longitude: lng })
    }
  }

  const changeLat = useEventCallback((event: ChangeEvent<HTMLInputElement>) => {
    emit(event.target.value, coords.longitude, coords.zoom)
  })

  const changeLng = useEventCallback((event: ChangeEvent<HTMLInputElement>) => {
    emit(coords.latitude, event.target.value, coords.zoom)
  })

  const changeZoom = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      emit(coords.latitude, coords.longitude, event.target.value)
    },
  )

  return (
    <Box render={<div {...stylex.props(styles.mapGrid)} />}>
      <Stack>
        <Label htmlFor={controlId}>Latitude</Label>
        <Input
          id={controlId}
          type="number"
          step="any"
          min={-90}
          max={90}
          placeholder="-6.2088"
          aria-label={`${field.label || "Map"} latitude`}
          value={coords.latitude}
          disabled={preview}
          aria-invalid={invalid}
          aria-describedby={describedBy}
          onChange={changeLat}
        />
      </Stack>
      <Stack>
        <Label htmlFor={`${controlId}-lng`}>Longitude</Label>
        <Input
          id={`${controlId}-lng`}
          type="number"
          step="any"
          min={-180}
          max={180}
          placeholder="106.8456"
          aria-label={`${field.label || "Map"} longitude`}
          value={coords.longitude}
          disabled={preview}
          aria-invalid={invalid}
          aria-describedby={describedBy}
          onChange={changeLng}
        />
      </Stack>
      <Stack>
        <Label htmlFor={`${controlId}-zoom`}>Zoom</Label>
        <Input
          id={`${controlId}-zoom`}
          type="number"
          min={0}
          max={22}
          placeholder="12"
          aria-label={`${field.label || "Map"} zoom`}
          value={coords.zoom}
          disabled={preview}
          aria-invalid={invalid}
          aria-describedby={describedBy}
          onChange={changeZoom}
        />
      </Stack>
    </Box>
  )
}

export function MeasurementFieldInput({
  field,
  value,
  onChange,
  preview,
  controlId,
  error,
  describedBy,
}: ExtraInputProps) {
  const invalid = error ? true : undefined
  const allowedUnits = field.constraints?.units
  const hasRestricted = Boolean(allowedUnits && allowedUnits.length > 0)
  const measurement = readMeasurement(value, allowedUnits?.[0] ?? "m2")

  const changeAmount = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      onChange?.({ value: event.target.value, unit: measurement.unit })
    },
  )

  const changeUnit = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      onChange?.({ value: measurement.value, unit: event.target.value })
    },
  )

  const selectUnit = useEventCallback((next: string | null) => {
    if (next !== null) onChange?.({ value: measurement.value, unit: next })
  })

  return (
    <Box render={<div {...stylex.props(styles.pair)} />}>
      <Input
        id={controlId}
        type="text"
        inputMode="decimal"
        placeholder="0"
        aria-label={`${field.label || "Measurement"} value`}
        value={measurement.value}
        disabled={preview}
        aria-invalid={invalid}
        aria-describedby={describedBy}
        onChange={changeAmount}
      />
      {hasRestricted && allowedUnits ? (
        <Select
          value={measurement.unit}
          disabled={preview}
          onValueChange={selectUnit}
        >
          <SelectTrigger
            id={`${controlId}-unit`}
            aria-label={`${field.label || "Measurement"} unit`}
          >
            <SelectValue />
          </SelectTrigger>
          <SelectPopup>
            {allowedUnits.map((unit) => (
              <SelectItem key={unit} value={unit}>
                {unit}
              </SelectItem>
            ))}
          </SelectPopup>
        </Select>
      ) : (
        <Box render={<div {...stylex.props(styles.unitBox)} />}>
          <Input
            id={`${controlId}-unit`}
            type="text"
            list={`${controlId}-units`}
            placeholder="m2"
            aria-label={`${field.label || "Measurement"} unit`}
            value={measurement.unit}
            disabled={preview}
            aria-invalid={invalid}
            aria-describedby={describedBy}
            onChange={changeUnit}
          />
          <datalist id={`${controlId}-units`}>
            {commonUnits.map((unit) => (
              <option key={unit} value={unit}>
                {unit}
              </option>
            ))}
          </datalist>
        </Box>
      )}
    </Box>
  )
}

export function ComputedFieldInput({
  value,
  controlId,
  describedBy,
}: ExtraInputProps) {
  const display = value != null && !(value instanceof Object) ? `${value}` : ""

  return (
    <Stack>
      <Input
        id={controlId}
        type="text"
        value={display}
        placeholder="Calculated automatically on save"
        readOnly
        disabled
        aria-describedby={describedBy}
      />
      <Text tone="muted" size="small">
        Read-only value calculated automatically by the server.
      </Text>
    </Stack>
  )
}

const styles = stylex.create({
  colorRow: {
    display: "grid",
    gridTemplateColumns: "auto minmax(0, 1fr)",
    gap: `calc(${tokens["--spacing"]} * 2)`,
    alignItems: "center",
  },
  swatch: {
    inlineSize: "2.5rem",
    blockSize: "2.5rem",
    padding: 0,
    borderWidth: 1,
    borderStyle: "solid",
    borderColor: tokens["--border"],
    borderRadius: tokens["--radius"],
    backgroundColor: "transparent",
  },
  mapGrid: {
    display: "grid",
    gridTemplateColumns: "repeat(auto-fit, minmax(min(100%, 8rem), 1fr))",
    gap: `calc(${tokens["--spacing"]} * 2)`,
  },
  pair: {
    display: "grid",
    gridTemplateColumns: "minmax(0, 1fr) auto",
    gap: `calc(${tokens["--spacing"]} * 2)`,
    alignItems: "center",
  },
  unitBox: {
    inlineSize: "7rem",
  },
})
