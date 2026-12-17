"use client";

import { useState } from "react";
import { Field, NativeSelect } from "@chakra-ui/react";
import { suggestedBaseTariff, type BaseTariff } from "./base-tariff";
import { formatIDR } from "./decimal";

type Props = {
  name: string; label: string; options: BaseTariff[]; eligible: boolean;
  eventTime?: string | null; disabled: boolean; onChange: () => void;
};

export function BaseTariffField(props: Props) {
  const suggested = suggestedBaseTariff(props.options, props.eligible && !props.disabled, props.eventTime);
  // A time change invalidates the previous selection, including a manual one.
  return <TariffSelection key={[props.name, props.eventTime, suggested?.id].join(":")} {...props} suggested={suggested} />;
}

function TariffSelection({ name, label, options, disabled, onChange, suggested }: Props & { suggested?: BaseTariff }) {
  const [value, setValue] = useState(suggested?.id ?? "");
  return <Field.Root required disabled={disabled}>
    <Field.Label>{label}</Field.Label>
    <NativeSelect.Root disabled={disabled}>
      <NativeSelect.Field name={name} value={value} aria-required onChange={event => {
        setValue(event.currentTarget.value); onChange();
      }}>
        <option value="">Pilih…</option>
        {options.map(row => <option key={row.id} value={row.id}>{row.code} · {row.name} · {formatIDR(row.price)}</option>)}
      </NativeSelect.Field>
      <NativeSelect.Indicator />
    </NativeSelect.Root>
    {!disabled && <Field.HelperText role="status" color={suggested && value === suggested.id ? "brand.700" : "fg.muted"}>
      {suggested && value === suggested.id
        ? `Tarif umum dipilih otomatis · ${formatIDR(suggested.price)} per satuan. Periksa sebelum konfirmasi.`
        : !options.length ? "Tarif umum belum tersedia. Periksa referensi layanan."
        : "Pilih dan periksa tarif umum sesuai waktu layanan."}
    </Field.HelperText>}
  </Field.Root>;
}
