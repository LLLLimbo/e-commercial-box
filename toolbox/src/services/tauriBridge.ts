import type { ClientPlatform } from '@/types/domain';

export interface AuthTokensPayload {
  userId: string;
  refreshToken: string;
  accessToken?: string | null;
}

export interface LocalSettingEntry {
  key: string;
  value: string;
  updatedAt: number;
}

export interface ProjectMirrorRecord {
  projectId: string;
  userId: string;
  name: string;
  heroCount: number;
  detailCount: number;
  coverAssetId?: string | null;
  cloudExpiresAt: number;
  syncedAt: number;
}

export interface CacheStats {
  cacheDir: string;
  totalBytes: number;
  totalCount: number;
  redownloadableBytes: number;
  redownloadableCount: number;
  expiredOnlyBytes: number;
  expiredOnlyCount: number;
}

export interface CacheChangeDirResult {
  newDir: string;
  migratedFiles: number;
  migratedBytes: number;
}

export interface CacheCleanupResult {
  freedBytes: number;
  deletedCount: number;
}

export interface ExportProjectRequest {
  userId: string;
  projectId: string;
  projectName: string;
  targetPath: string;
  format: 'folder' | 'zip';
  cloudExpiresAt: number;
  productInfo: {
    title: string;
    specifications: string;
    saleQuantity?: string;
    compositionSummary?: string;
  };
  items: Array<{
    assetId: string;
    orderIndex: number;
    kind: 'HERO' | 'DETAIL';
    imageRole: string;
    title: string;
    fileName: string;
    width?: number;
    height?: number;
    ratioValid?: boolean;
    presignedUrl?: string;
    expectedSha256?: string;
    mimeType?: string;
  }>;
}

export interface ExportResult {
  outputPath: string;
  exportedCount: number;
  heroCount: number;
  detailCount: number;
  fetchedFromCloudCount: number;
  manifestFile: string;
}

export interface UpdateCheckResult {
  available: boolean;
  currentVersion: string;
  latestVersion?: string | null;
  notes?: string | null;
  isForce: boolean;
  pubDate?: string | null;
  installed: boolean;
}

export function isTauriRuntime(): boolean {
  return (
    typeof window !== 'undefined' &&
    Boolean((window as unknown as { __TAURI_INTERNALS__?: unknown }).__TAURI_INTERNALS__)
  );
}

export function detectClientPlatform(): ClientPlatform {
  if (typeof navigator === 'undefined') return 'windows-x86_64';
  const ua = navigator.userAgent.toLowerCase();
  if (ua.includes('mac')) {
    return ua.includes('arm') || ua.includes('apple') ? 'macos-aarch64' : 'macos-x86_64';
  }
  return 'windows-x86_64';
}

export function isMacOSPlatform(): boolean {
  return detectClientPlatform().startsWith('macos');
}

export function getDefaultExportDir(): string {
  return isMacOSPlatform() ? '~/Documents/OzonExports' : 'C:\\Users\\Bear\\Documents\\OzonExports';
}

export function sanitizeExportSegment(name: string): string {
  const cleaned = name
    .replace(/[\\/:*?"<>|]/g, '_')
    .replace(/\s+/g, ' ')
    .trim();
  return cleaned || 'ozon-project';
}

export function buildExportTargetPath(
  baseDir: string,
  projectName: string,
  format: 'folder' | 'zip',
): string {
  const rawBase = baseDir.trim() || getDefaultExportDir();
  const sep = rawBase.includes('/') && !rawBase.includes('\\') ? '/' : isMacOSPlatform() ? '/' : '\\';
  const cleanBase = rawBase.replace(/[\\/]+$/, '');
  const safeName = sanitizeExportSegment(projectName);

  if (format === 'zip') {
    if (/\.zip$/i.test(cleanBase)) return cleanBase;
    return `${cleanBase}${sep}${safeName}.zip`;
  }

  const suffixPattern = new RegExp(`[\\\\/]${safeName.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}$`);
  if (suffixPattern.test(cleanBase)) return cleanBase;
  return `${cleanBase}${sep}${safeName}`;
}

async function invokeTauri<T>(cmd: string, args?: Record<string, unknown>): Promise<T> {
  const { invoke } = await import('@tauri-apps/api/core');
  return invoke<T>(cmd, args);
}

const LS_PREFIX = 'ozon_toolbox_';

function readLS<T>(key: string, fallback: T): T {
  try {
    const raw = window.localStorage.getItem(`${LS_PREFIX}${key}`);
    return raw ? (JSON.parse(raw) as T) : fallback;
  } catch {
    return fallback;
  }
}

function writeLS(key: string, value: unknown): void {
  try {
    window.localStorage.setItem(`${LS_PREFIX}${key}`, JSON.stringify(value));
  } catch {
    // Ignore storage quota errors in fallback mode
  }
}

export const tauriBridge = {
  async saveTokens(payload: AuthTokensPayload): Promise<void> {
    if (isTauriRuntime()) {
      await invokeTauri('auth_save_tokens', { payload });
      return;
    }
    writeLS(`tokens_${payload.userId}`, payload);
    writeLS('active_user_id', payload.userId);
  },

  async loadTokens(userId?: string): Promise<AuthTokensPayload | null> {
    if (isTauriRuntime()) {
      return invokeTauri<AuthTokensPayload | null>('auth_load_tokens', { userId: userId ?? null });
    }
    const targetId = userId ?? readLS<string | null>('active_user_id', null);
    if (!targetId) return null;
    return readLS<AuthTokensPayload | null>(`tokens_${targetId}`, null);
  },

  async clearTokens(userId?: string): Promise<void> {
    if (isTauriRuntime()) {
      await invokeTauri('auth_clear_tokens', { userId: userId ?? null });
      return;
    }
    const targetId = userId ?? readLS<string | null>('active_user_id', null);
    if (targetId) {
      window.localStorage.removeItem(`${LS_PREFIX}tokens_${targetId}`);
    }
    window.localStorage.removeItem(`${LS_PREFIX}active_user_id`);
  },

  async getLocalSetting(key: string, userId?: string): Promise<string | null> {
    if (isTauriRuntime()) {
      const res = await invokeTauri<LocalSettingEntry | null>('local_settings_get', {
        key,
        userId: userId ?? null,
      });
      return res?.value ?? null;
    }
    const scope = userId ? `${userId}_` : 'global_';
    return readLS<string | null>(`setting_${scope}${key}`, null);
  },

  async setLocalSetting(key: string, value: string, userId?: string): Promise<void> {
    if (isTauriRuntime()) {
      await invokeTauri('local_settings_set', {
        key,
        value,
        userId: userId ?? null,
      });
      return;
    }
    const scope = userId ? `${userId}_` : 'global_';
    writeLS(`setting_${scope}${key}`, value);
  },

  async cacheStoreFromUrl(request: {
    userId: string;
    projectId: string;
    assetId: string;
    url: string;
    expectedSha256?: string;
    mimeType?: string;
    cloudExpiresAt: number;
  }): Promise<{ assetUrl: string; thumbUrl: string; fileSize: number }> {
    if (isTauriRuntime()) {
      return invokeTauri('cache_store_from_url', { request });
    }
    writeLS(`cached_asset_${request.userId}_${request.assetId}`, {
      url: request.url,
      cloudExpiresAt: request.cloudExpiresAt,
      fileSize: 286720,
    });
    return {
      assetUrl: request.url,
      thumbUrl: request.url,
      fileSize: 286720,
    };
  },

  async cacheResolveAsset(userId: string, assetId: string): Promise<{ hit: boolean; url?: string }> {
    if (isTauriRuntime()) {
      const res = await invokeTauri<
        { status: 'hit'; asset: { assetUrl: string } } | { status: 'miss'; assetId: string }
      >('cache_resolve_asset', { userId, assetId });
      return res.status === 'hit' ? { hit: true, url: res.asset.assetUrl } : { hit: false };
    }
    const cached = readLS<{ url: string } | null>(`cached_asset_${userId}_${assetId}`, null);
    return cached ? { hit: true, url: cached.url } : { hit: false };
  },

  async cacheGetStats(userId: string): Promise<CacheStats> {
    if (isTauriRuntime()) {
      return invokeTauri<CacheStats>('cache_get_stats', { userId });
    }
    const customDir = readLS<string>('setting_global_cache_dir', 'C:\\Users\\Bear\\AppData\\Local\\OzonToolbox\\cache');
    const cleared = readLS<boolean>(`cache_cleared_${userId}`, false);
    if (cleared) {
      return {
        cacheDir: customDir,
        totalBytes: 0,
        totalCount: 0,
        redownloadableBytes: 0,
        redownloadableCount: 0,
        expiredOnlyBytes: 0,
        expiredOnlyCount: 0,
      };
    }
    return {
      cacheDir: customDir,
      totalBytes: 18_420_000,
      totalCount: 11,
      redownloadableBytes: 12_900_000,
      redownloadableCount: 8,
      expiredOnlyBytes: 5_520_000,
      expiredOnlyCount: 3,
    };
  },

  async cacheChangeDir(newDir: string): Promise<CacheChangeDirResult> {
    if (isTauriRuntime()) {
      return invokeTauri<CacheChangeDirResult>('cache_change_dir', { newDir });
    }
    writeLS('setting_global_cache_dir', newDir);
    return {
      newDir,
      migratedFiles: 11,
      migratedBytes: 18_420_000,
    };
  },

  async cacheCleanup(
    userId: string,
    mode: 'redownloadable_7d' | 'all',
  ): Promise<CacheCleanupResult> {
    if (isTauriRuntime()) {
      return invokeTauri<CacheCleanupResult>('cache_cleanup', { userId, mode });
    }
    if (mode === 'all') {
      writeLS(`cache_cleared_${userId}`, true);
      return { freedBytes: 18_420_000, deletedCount: 11 };
    }
    return { freedBytes: 12_900_000, deletedCount: 8 };
  },

  async projectMirrorUpsert(record: ProjectMirrorRecord): Promise<void> {
    if (isTauriRuntime()) {
      await invokeTauri('project_mirror_upsert', { record });
    }
  },

  async projectMirrorDelete(userId: string, projectId: string): Promise<void> {
    if (isTauriRuntime()) {
      await invokeTauri('project_mirror_delete', { userId, projectId });
    }
  },

  async exportProjectImages(request: ExportProjectRequest): Promise<ExportResult> {
    const resolvedTargetPath = buildExportTargetPath(
      request.targetPath,
      request.projectName,
      request.format,
    );
    const normalizedRequest: ExportProjectRequest = {
      ...request,
      targetPath: resolvedTargetPath,
    };

    if (isTauriRuntime()) {
      return invokeTauri<ExportResult>('export_project_images', { request: normalizedRequest });
    }
    const heroCount = normalizedRequest.items.filter((i) => i.kind === 'HERO').length;
    const detailCount = normalizedRequest.items.filter((i) => i.kind === 'DETAIL').length;
    const sep = resolvedTargetPath.includes('/') && !resolvedTargetPath.includes('\\') ? '/' : '\\';
    return {
      outputPath: resolvedTargetPath,
      exportedCount: normalizedRequest.items.length,
      heroCount,
      detailCount,
      fetchedFromCloudCount: 0,
      manifestFile:
        normalizedRequest.format === 'zip'
          ? 'README-商品说明.txt'
          : `${resolvedTargetPath}${sep}README-商品说明.txt`,
    };
  },

  async announcementMarkRead(userId: string, announcementId: string): Promise<void> {
    if (isTauriRuntime()) {
      await invokeTauri('announcement_mark_read', { userId, announcementId });
      return;
    }
    const existing = readLS<string[]>(`read_announcements_${userId}`, []);
    if (!existing.includes(announcementId)) {
      writeLS(`read_announcements_${userId}`, [...existing, announcementId]);
    }
  },

  async announcementListRead(userId: string): Promise<string[]> {
    if (isTauriRuntime()) {
      const rows = await invokeTauri<Array<{ announcementId: string }>>('announcement_list_read', {
        userId,
      });
      return rows.map((r) => r.announcementId);
    }
    return readLS<string[]>(`read_announcements_${userId}`, []);
  },

  async checkUpdates(autoInstall = false): Promise<UpdateCheckResult> {
    if (isTauriRuntime()) {
      return invokeTauri<UpdateCheckResult>('updater_check_and_install', { autoInstall });
    }
    return {
      available: false,
      currentVersion: '1.0.0',
      latestVersion: '1.0.0',
      notes: null,
      isForce: false,
      installed: false,
    };
  },

  async windowControl(action: 'minimize' | 'toggleMaximize' | 'close'): Promise<void> {
    if (!isTauriRuntime()) return;
    const { getCurrentWindow } = await import('@tauri-apps/api/window');
    const win = getCurrentWindow();
    if (action === 'minimize') await win.minimize();
    if (action === 'toggleMaximize') await win.toggleMaximize();
    if (action === 'close') await win.close();
  },
};
