import { overviewAPI } from '../api/client.js'
import { quickLinkId } from './quickLinks.js'

// 快捷导航偏好（排序/隐藏/删除/手动链接）以服务端 config.json 为准，
// localStorage 只作首屏缓存和离线兜底，清浏览器数据、换设备都不丢。

export const quickLinkPrefsKey = 'docker_copilot_overview_quick_links'

export function emptyQuickLinkPrefs() {
  return { order: [], hidden: {}, deleted: {}, manual: [] }
}

export function normalizeQuickLinkPrefs(parsed) {
  const source = parsed && typeof parsed === 'object' ? parsed : {}
  const manual = Array.isArray(source.manual) ? source.manual : []
  const migrateMap = new Map(manual.map(link => [String(link?.id || ''), quickLinkId(link)]).filter(([oldId, nextId]) => oldId && nextId))
  const migrateRecord = (value) => Object.fromEntries(Object.entries(value && typeof value === 'object' ? value : {}).map(([key, item]) => [migrateMap.get(key) || key, item]))
  return {
    order: Array.from(new Set((Array.isArray(source.order) ? source.order : []).map(item => migrateMap.get(item) || item))),
    hidden: migrateRecord(source.hidden),
    deleted: migrateRecord(source.deleted),
    manual: manual.map(link => ({ ...link, id: quickLinkId(link) })),
  }
}

export function loadLocalQuickLinkPrefs() {
  try {
    return normalizeQuickLinkPrefs(JSON.parse(localStorage.getItem(quickLinkPrefsKey) || '{}'))
  } catch {
    return emptyQuickLinkPrefs()
  }
}

export function saveLocalQuickLinkPrefs(prefs) {
  try {
    localStorage.setItem(quickLinkPrefsKey, JSON.stringify(prefs))
  } catch {
    // localStorage 不可用时忽略，服务端仍是准的
  }
}

export function isEmptyQuickLinkPrefs(prefs) {
  return !prefs
    || ((prefs.order || []).length === 0
      && Object.keys(prefs.hidden || {}).length === 0
      && Object.keys(prefs.deleted || {}).length === 0
      && (prefs.manual || []).length === 0)
}

// 返回服务端保存的偏好；服务端还没有（null）或请求失败时返回 null。
export async function fetchServerQuickLinkPrefs() {
  const response = await overviewAPI.getQuickLinks()
  const prefs = response.data?.data?.prefs
  if (!prefs || typeof prefs !== 'object') return null
  return normalizeQuickLinkPrefs(prefs)
}

export async function saveServerQuickLinkPrefs(prefs) {
  await overviewAPI.saveQuickLinks(prefs)
}

// 从容器/Compose 页添加手动链接：以服务端偏好为底合并，避免覆盖
// 其他浏览器排好的顺序；服务端读不到时退回本地缓存。
export async function addManualQuickLink(link) {
  let prefs = null
  try {
    prefs = await fetchServerQuickLinkPrefs()
  } catch {
    prefs = null
  }
  if (!prefs) prefs = loadLocalQuickLinkPrefs()
  prefs.manual = (prefs.manual || []).filter(item => item.id !== link.id).concat(link)
  delete prefs.hidden[link.id]
  delete prefs.deleted[link.id]
  if (!prefs.order.includes(link.id)) prefs.order.push(link.id)
  saveLocalQuickLinkPrefs(prefs)
  try {
    await saveServerQuickLinkPrefs(prefs)
  } catch {
    // 保存失败不阻塞添加，本地缓存还在，下次打开概览页会再同步
  }
  window.dispatchEvent(new Event('storage'))
  window.dispatchEvent(new CustomEvent('docker-copilot-quick-links-updated'))
  return prefs
}
