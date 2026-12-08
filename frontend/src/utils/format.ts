const moneyFormatter = new Intl.NumberFormat('ru-RU', {
  minimumFractionDigits: 0,
  maximumFractionDigits: 2,
})

export const formatMoney = (value: number | null | undefined): string =>
  moneyFormatter.format(value ?? 0)