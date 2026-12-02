export type RetentionTier =
  | 'safe'
  | 'warning'
  | 'expired_cached'
  | 'expired_uncached';

export interface RetentionState {
  tier: RetentionTier;
  isExpired: boolean;
  isReadOnly: boolean;
  remainingHours: number;
  remainingDays: number;
  badgeText: string;
  shortCardBadge: string;
  readonlyBannerText: string | null;
}

const HOUR_MS = 3600 * 1000;
const DAY_MS = 24 * HOUR_MS;

/**
 * Evaluates the 4-tier 7-day cloud retention state aligned with docs/ui-ux-design.md §6.1:
 * 1. Safe (0-5 days, >48h remaining): green/neutral
 * 2. Warning (5-7 days, <=48h remaining): amber warning
 * 3. Expired + Local Cache hit: neutral gray read-only
 * 4. Expired + No Local Cache: empty/unavailable state
 */
export function evaluateRetention(
  expiresAtIso: string,
  isCachedLocally: boolean,
  nowMs: number = Date.now(),
): RetentionState {
  const expiresMs = new Date(expiresAtIso).getTime();
  const diffMs = Number.isNaN(expiresMs) ? 0 : expiresMs - nowMs;

  if (diffMs <= 0) {
    if (isCachedLocally) {
      return {
        tier: 'expired_cached',
        isExpired: true,
        isReadOnly: true,
        remainingHours: 0,
        remainingDays: 0,
        badgeText: '云端已过期 · 本地只读',
        shortCardBadge: '已过期只读',
        readonlyBannerText:
          '该作品云端原图与成图已超过 7 天自动清理，已转为只读模式。您仍可预览、切换已缓存版本或导出本地文件；如需新图请新建创作。',
      };
    }

    return {
      tier: 'expired_uncached',
      isExpired: true,
      isReadOnly: true,
      remainingHours: 0,
      remainingDays: 0,
      badgeText: '云端已过期且无本地缓存',
      shortCardBadge: '已过期无缓存',
      readonlyBannerText:
        '该作品云端原图与成图已超过 7 天清理期，且本机无本地缓存，无法再次下载。如需新图请新建创作。',
    };
  }

  const remainingHours = Math.max(1, Math.ceil(diffMs / HOUR_MS));
  const remainingDays = Math.max(1, Math.ceil(diffMs / DAY_MS));

  if (diffMs <= 48 * HOUR_MS) {
    return {
      tier: 'warning',
      isExpired: false,
      isReadOnly: false,
      remainingHours,
      remainingDays,
      badgeText: `⚠️ 云端剩 ${remainingHours} 小时，请及时导出`,
      shortCardBadge: `剩 ${remainingHours} 小时`,
      readonlyBannerText: null,
    };
  }

  return {
    tier: 'safe',
    isExpired: false,
    isReadOnly: false,
    remainingHours,
    remainingDays,
    badgeText: `云端剩 ${remainingDays} 天 · ${isCachedLocally ? '已本地缓存' : '仅云端'}`,
    shortCardBadge: `云端剩 ${remainingDays} 天`,
    readonlyBannerText: null,
  };
}
