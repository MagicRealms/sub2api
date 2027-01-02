import { useI18n } from 'vue-i18n'
import type { Cycle } from './rules'

export function useCopy() {
  const { locale } = useI18n()
  const tr = (zh: string, en: string) => locale?.value === 'en' ? en : zh
  const cycleName = (cycle: Cycle) => cycle === 'rolling' ? tr('近 30 天', 'Last 30 days') : tr('当月', 'Calendar month')
  const when = (date: string) => new Date(date).toLocaleString(tr('zh-CN', 'en-GB'), { timeZone: 'Asia/Shanghai', hour12: false })
  return { tr, cycleName, when }
}
