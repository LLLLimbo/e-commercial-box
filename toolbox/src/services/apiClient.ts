import type {
  AnnouncementItem,
  AppUpdateInfo,
  OzonAnalysisResult,
  ProjectRecord,
  QuotaLedgerItem,
  QuotaSummary,
  RedeemResult,
  SupportGroupItem,
  UserProfile,
} from '@/types/domain';
import { detectClientPlatform, tauriBridge } from '@/services/tauriBridge';
import {
  APP_VERSION,
  apiRawGetJson,
  apiRequest,
  buildApiHeaders,
  getApiBaseUrl,
  getAuthSession,
  isLiveBackendEnabled,
  setAuthSession,
} from '@/services/httpTransport';
import {
  applyBackendRunDTO,
  applyBackendRunEvent,
  assertSanitizedPayload,
  fromBackendBriefCache,
  fromBackendProjectDetail,
  fromBackendProjectListItem,
  fromBackendUpdateResponse,
  toBackendOzonProduct,
  toBackendOzonReferences,
  type BackendBriefCacheDTO,
  type BackendProjectDetail,
  type BackendProjectListItem,
  type BackendRunDTO,
  type BackendRunEvent,
  type BackendTauriUpdateResponse,
} from '@/services/apiMappers';
import { maskPhone } from '@/utils/format';

export { APP_VERSION };

interface BackendAuthResponse {
  accessToken: string;
  refreshToken: string;
  user: {
    id: string;
    phone: string;
    availableQuota: number;
    frozenQuota: number;
    totalGenerated: number;
  };
}

let sandboxApiPromise: Promise<typeof import('./mockSandbox')['sandboxApi']> | null = null;
function loadSandboxApi() {
  sandboxApiPromise ??= import('./mockSandbox').then((m) => m.sandboxApi);
  return sandboxApiPromise;
}

async function persistLiveAuth(data: BackendAuthResponse): Promise<{ user: UserProfile; accessToken: string }> {
  const user: UserProfile = {
    id: data.user.id,
    phone: data.user.phone,
    maskedPhone: maskPhone(data.user.phone),
  };
  setAuthSession({ userId: user.id, accessToken: data.accessToken, refreshToken: data.refreshToken });
  await tauriBridge.saveTokens({
    userId: user.id,
    accessToken: data.accessToken,
    refreshToken: data.refreshToken,
  });
  return { user, accessToken: data.accessToken };
}

async function fetchLiveQuotaSnapshot(): Promise<{ quota: QuotaSummary; ledger: QuotaLedgerItem[] }> {
  const [quota, ledgerPage] = await Promise.all([
    apiRequest<QuotaSummary>('/api/v1/quota/summary'),
    apiRequest<{ items: QuotaLedgerItem[] }>('/api/v1/quota/ledger?page=1&pageSize=50'),
  ]);
  return { quota, ledger: ledgerPage.items ?? [] };
}

async function resolveAssetDisplayUrl(userId: string, projectId: string, assetId: string, expiresAtIso: string): Promise<string> {
  const cached = await tauriBridge.cacheResolveAsset(userId, assetId);
  if (cached.hit && cached.url) return cached.url;
  try {
    const res = await apiRequest<{ downloadUrl: string }>(`/api/v1/assets/${assetId}/download-url`);
    if (res.downloadUrl) {
      await tauriBridge.cacheStoreFromUrl({
        userId,
        projectId,
        assetId,
        url: res.downloadUrl,
        cloudExpiresAt: Math.floor(new Date(expiresAtIso).getTime() / 1000),
      });
      return res.downloadUrl;
    }
  } catch {
    // Asset expired from cloud (410) or offline
  }
  return '';
}

async function syncProjectUploads(project: ProjectRecord, backendProjectId: string): Promise<ProjectRecord> {
  const updatedRefs = [...project.references];
  for (let i = 0; i < updatedRefs.length; i += 1) {
    const ref = updatedRefs[i];
    if (ref.assetId) continue;

    const kind = ref.isMainAnchor ? 'source_main' : 'source_ref';
    const presign = await apiRequest<{
      assetId: string;
      objectKey: string;
      uploadUrl: string;
      headers?: Record<string, string>;
    }>(`/api/v1/projects/${backendProjectId}/assets/presign-upload`, {
      method: 'POST',
      body: JSON.stringify({
        fileName: ref.fileName,
        mimeType: ref.mimeType,
        fileSize: ref.fileSize,
        kind,
        sortOrder: i,
      }),
    });

    const uploadBody: BodyInit =
      ref.rawFile ?? new Blob([new Uint8Array(Math.min(ref.fileSize, 64))], { type: ref.mimeType });
    const putHeaders = new Headers(presign.headers);
    if (!putHeaders.has('Content-Type')) {
      putHeaders.set('Content-Type', ref.mimeType);
    }
    const putRes = await fetch(presign.uploadUrl, {
      method: 'PUT',
      headers: putHeaders,
      body: uploadBody,
    });
    if (!putRes.ok) {
      throw new Error(`上传图片「${ref.fileName}」失败 (HTTP ${putRes.status})`);
    }

    await apiRequest(`/api/v1/projects/${backendProjectId}/assets/confirm`, {
      method: 'POST',
      body: JSON.stringify({
        assetId: presign.assetId,
        objectKey: presign.objectKey,
        fileName: ref.fileName,
        mimeType: ref.mimeType,
        kind,
        sortOrder: i,
      }),
    });

    updatedRefs[i] = { ...ref, assetId: presign.assetId, objectKey: presign.objectKey };
  }

  const nextProject = { ...project, id: backendProjectId, references: updatedRefs };
  await apiRequest(`/api/v1/projects/${backendProjectId}`, {
    method: 'PATCH',
    body: JSON.stringify({
      name: nextProject.name,
      ozonProduct: toBackendOzonProduct(nextProject.ozonProduct),
      ozonReferences: toBackendOzonReferences(updatedRefs),
      userDirection: nextProject.userDirection,
      heroCount: nextProject.heroCount,
      detailCount: nextProject.detailCount,
      advancedMode: nextProject.advancedMode,
    }),
  });
  return nextProject;
}

async function ensureBackendProject(project: ProjectRecord): Promise<ProjectRecord> {
  const isLocalDraft = project.id.startsWith('proj-');
  let backendId = project.id;

  if (isLocalDraft) {
    const created = await apiRequest<BackendProjectDetail>('/api/v1/projects', {
      method: 'POST',
      body: JSON.stringify({
        name: project.name,
        ozonProduct: toBackendOzonProduct(project.ozonProduct),
        userDirection: project.userDirection,
        heroCount: project.heroCount,
        detailCount: project.detailCount,
        advancedMode: project.advancedMode,
      }),
    });
    backendId = created.id;
  }

  return syncProjectUploads(project, backendId);
}

export const apiClient = {
  async sendSmsCode(phone: string, purpose: 'register' | 'reset_password'): Promise<{ cooldownSeconds: number }> {
    if (await isLiveBackendEnabled()) {
      return apiRequest<{ cooldownSeconds: number }>('/api/v1/auth/sms/send', {
        method: 'POST',
        body: JSON.stringify({ phone, purpose }),
      });
    }
    return (await loadSandboxApi()).sendSmsCode(phone, purpose);
  },

  async login(phone: string, password: string): Promise<{ user: UserProfile; accessToken: string }> {
    if (await isLiveBackendEnabled()) {
      const data = await apiRequest<BackendAuthResponse>('/api/v1/auth/login', {
        method: 'POST',
        body: JSON.stringify({
          phone,
          password,
          deviceId: 'desktop-main',
          platform: detectClientPlatform().startsWith('macos') ? 'macos' : 'windows',
          appVersion: APP_VERSION,
        }),
      });
      return persistLiveAuth(data);
    }
    return (await loadSandboxApi()).login(phone, password);
  },

  async register(phone: string, smsCode: string, password: string): Promise<{ user: UserProfile; accessToken: string }> {
    if (await isLiveBackendEnabled()) {
      const data = await apiRequest<BackendAuthResponse>('/api/v1/auth/register', {
        method: 'POST',
        body: JSON.stringify({
          phone,
          smsCode,
          password,
          deviceId: 'desktop-main',
          platform: detectClientPlatform().startsWith('macos') ? 'macos' : 'windows',
          appVersion: APP_VERSION,
        }),
      });
      return persistLiveAuth(data);
    }
    return (await loadSandboxApi()).register(phone, smsCode, password);
  },

  async resetPassword(phone: string, smsCode: string, newPassword: string): Promise<void> {
    if (await isLiveBackendEnabled()) {
      await apiRequest('/api/v1/auth/password/reset', {
        method: 'POST',
        body: JSON.stringify({ phone, smsCode, newPassword }),
      });
      return;
    }
    return (await loadSandboxApi()).resetPassword(phone, smsCode, newPassword);
  },

  async changePassword(oldPassword: string, newPassword: string): Promise<void> {
    if (await isLiveBackendEnabled()) {
      await apiRequest('/api/v1/auth/password/change', {
        method: 'POST',
        body: JSON.stringify({ oldPassword, newPassword }),
      });
      return;
    }
    return (await loadSandboxApi()).changePassword(oldPassword, newPassword);
  },

  async logout(): Promise<void> {
    if (await isLiveBackendEnabled()) {
      try {
        await apiRequest('/api/v1/auth/logout', { method: 'POST', body: '{}' });
      } catch {
        // Ignore network errors on logout
      }
      setAuthSession(null);
    } else {
      await (await loadSandboxApi()).logout();
    }
    await tauriBridge.clearTokens();
  },

  async restoreSessionTokens(tokens: { userId: string; accessToken?: string | null; refreshToken: string }): Promise<void> {
    setAuthSession({
      userId: tokens.userId,
      accessToken: tokens.accessToken || '',
      refreshToken: tokens.refreshToken,
    });
  },

  async getBootstrapData(): Promise<{
    quota: QuotaSummary;
    ledger: QuotaLedgerItem[];
    projects: ProjectRecord[];
    announcements: AnnouncementItem[];
    supportGroups: SupportGroupItem[];
    updateInfo: AppUpdateInfo;
  }> {
    if (await isLiveBackendEnabled()) {
      const uid = getAuthSession().userId || 'current';
      const [snap, projPage, annRes, groupRes, updateInfo] = await Promise.all([
        fetchLiveQuotaSnapshot(),
        apiRequest<{ items: BackendProjectListItem[] }>('/api/v1/projects?page=1&pageSize=50'),
        apiRequest<{ items: AnnouncementItem[] }>('/api/v1/announcements'),
        apiRequest<{ items: SupportGroupItem[] }>('/api/v1/support-groups'),
        this.checkUpdates(),
      ]);

      const projects = await Promise.all(
        (projPage.items ?? []).map(async (item) => {
          const coverUrl = item.coverAssetId
            ? await resolveAssetDisplayUrl(uid, item.id, item.coverAssetId, item.expiresAt)
            : undefined;
          return fromBackendProjectListItem(item, uid, coverUrl);
        }),
      );

      return {
        quota: snap.quota,
        ledger: snap.ledger,
        projects,
        announcements: annRes.items ?? [],
        supportGroups: groupRes.items ?? [],
        updateInfo,
      };
    }

    return (await loadSandboxApi()).getBootstrapData();
  },

  async getProjectDetail(projectId: string): Promise<ProjectRecord | null> {
    if (!(await isLiveBackendEnabled())) {
      return (await loadSandboxApi()).getProjectDetail(projectId);
    }
    const uid = getAuthSession().userId || 'current';
    const detail = await apiRequest<BackendProjectDetail>(`/api/v1/projects/${projectId}`);
    assertSanitizedPayload(detail);

    const urlMap: Record<string, string> = {};
    await Promise.all(
      (detail.assets ?? []).map(async (asset) => {
        const u = await resolveAssetDisplayUrl(uid, detail.id, asset.id, asset.expiresAt);
        if (u) urlMap[asset.id] = u;
      }),
    );

    return fromBackendProjectDetail(detail, uid, urlMap);
  },

  async redeemCode(code: string): Promise<{ result: RedeemResult; quota: QuotaSummary; ledger: QuotaLedgerItem[] }> {
    if (await isLiveBackendEnabled()) {
      const result = await apiRequest<RedeemResult>('/api/v1/quota/redeem', {
        method: 'POST',
        body: JSON.stringify({ code, deviceId: 'desktop-main' }),
      });
      const snap = await fetchLiveQuotaSnapshot();
      return { result, quota: snap.quota, ledger: snap.ledger };
    }
    return (await loadSandboxApi()).redeemCode(code);
  },

  async analyzeProject(project: ProjectRecord): Promise<{ analysis: OzonAnalysisResult; project: ProjectRecord }> {
    if (await isLiveBackendEnabled()) {
      const synced = await ensureBackendProject(project);
      const res = await apiRequest<{ briefCache: BackendBriefCacheDTO; reanalyzeCount: number } | BackendBriefCacheDTO>(
        `/api/v1/projects/${synced.id}/analyze`,
        { method: 'POST', body: '{}' },
      );
      assertSanitizedPayload(res);
      const brief = 'briefCache' in res ? res.briefCache : res;
      const count = 'reanalyzeCount' in res ? res.reanalyzeCount : (synced.analysis?.reanalyzeCount ?? -1) + 1;
      const analysis = fromBackendBriefCache(brief, count)!;
      return { analysis, project: { ...synced, analysis } };
    }
    return (await loadSandboxApi()).analyzeProject(project);
  },

  async startGenerationRun(project: ProjectRecord): Promise<{
    project: ProjectRecord;
    quota: QuotaSummary;
    ledger: QuotaLedgerItem[];
  }> {
    if (await isLiveBackendEnabled()) {
      const synced = await ensureBackendProject(project);
      const run = await apiRequest<BackendRunDTO>(`/api/v1/projects/${synced.id}/runs`, {
        method: 'POST',
        body: '{}',
      });
      assertSanitizedPayload(run);
      const updatedProject = applyBackendRunDTO(synced, run);
      const snap = await fetchLiveQuotaSnapshot();
      return { project: updatedProject, quota: snap.quota, ledger: snap.ledger };
    }
    return (await loadSandboxApi()).startGenerationRun(project);
  },

  subscribeRunEvents(
    projectId: string,
    runId: string,
    onEvent: (ev: BackendRunEvent) => void,
    onSnapshot: (run: BackendRunDTO) => void,
  ): () => void {
    const controller = new AbortController();
    void (async () => {
      if (!(await isLiveBackendEnabled())) return;
      try {
        const res = await fetch(`${getApiBaseUrl()}/api/v1/projects/${projectId}/runs/${runId}/events`, {
          method: 'GET',
          headers: buildApiHeaders('GET'),
          signal: controller.signal,
        });
        if (!res.ok || !res.body) return;
        const reader = res.body.getReader();
        const decoder = new TextDecoder();
        let buffer = '';
        let currentEvent = 'message';

        while (true) {
          const { done, value } = await reader.read();
          if (done) break;
          buffer += decoder.decode(value, { stream: true });
          const lines = buffer.split('\n');
          buffer = lines.pop() ?? '';

          for (const rawLine of lines) {
            const line = rawLine.trim();
            if (!line) {
              currentEvent = 'message';
              continue;
            }
            if (line.startsWith('event:')) {
              currentEvent = line.slice(6).trim();
            } else if (line.startsWith('data:')) {
              const jsonText = line.slice(5).trim();
              try {
                const parsed = JSON.parse(jsonText);
                assertSanitizedPayload(parsed);
                if (currentEvent === 'snapshot') {
                  onSnapshot(parsed as BackendRunDTO);
                } else {
                  onEvent(parsed as BackendRunEvent);
                }
              } catch {
                // Ignore keepalive or partial frames
              }
            }
          }
        }
      } catch {
        // Stream aborted or disconnected
      }
    })();
    return () => controller.abort();
  },

  async getQuotaSnapshot(): Promise<{ quota: QuotaSummary; ledger: QuotaLedgerItem[] }> {
    if (await isLiveBackendEnabled()) {
      return fetchLiveQuotaSnapshot();
    }
    return (await loadSandboxApi()).getQuotaSnapshot();
  },

  async getRun(projectId: string, runId: string): Promise<BackendRunDTO> {
    const run = await apiRequest<BackendRunDTO>(`/api/v1/projects/${projectId}/runs/${runId}`);
    assertSanitizedPayload(run);
    return run;
  },

  applyRunEventToProject(project: ProjectRecord, ev: BackendRunEvent): ProjectRecord {
    return applyBackendRunEvent(project, ev);
  },

  async submitWaitingAnswer(
    project: ProjectRecord,
    payload: { answer?: string; skip?: boolean },
  ): Promise<ProjectRecord> {
    if ((await isLiveBackendEnabled()) && project.runId) {
      const run = await apiRequest<BackendRunDTO>(`/api/v1/runs/${project.runId}/answers`, {
        method: 'POST',
        body: JSON.stringify({ answer: payload.answer || '', skip: Boolean(payload.skip) }),
      });
      assertSanitizedPayload(run);
      return applyBackendRunDTO(project, run);
    }
    return (await loadSandboxApi()).submitWaitingAnswer(project, payload);
  },

  async confirmAdvancedCopy(
    project: ProjectRecord,
    edits: Array<{ sectionId: string; editableCopy: string; userOverrideNote: string }>,
  ): Promise<ProjectRecord> {
    if ((await isLiveBackendEnabled()) && project.runId) {
      const run = await apiRequest<BackendRunDTO>(`/api/v1/runs/${project.runId}/confirm-copy`, {
        method: 'POST',
        body: JSON.stringify({ pages: edits }),
      });
      assertSanitizedPayload(run);
      return applyBackendRunDTO(project, run);
    }
    return (await loadSandboxApi()).confirmAdvancedCopy(project, edits);
  },

  async completeSectionSlot(
    projectId: string,
    sectionId: string,
    simulateFail = false,
  ): Promise<{ project: ProjectRecord; quota: QuotaSummary; ledger: QuotaLedgerItem[] }> {
    return (await loadSandboxApi()).completeSectionSlot(projectId, sectionId, simulateFail);
  },

  async advanceQueuedSectionSlot(projectId: string, sectionId: string): Promise<ProjectRecord | null> {
    return (await loadSandboxApi()).advanceQueuedSectionSlot(projectId, sectionId);
  },

  async regenerateSection(
    project: ProjectRecord,
    sectionId: string,
    mode: 'recompose' | 'repaint' | 'replay',
    instruction?: string,
  ): Promise<{ project: ProjectRecord; quota: QuotaSummary; ledger: QuotaLedgerItem[] }> {
    if (await isLiveBackendEnabled()) {
      const endpoint = `/api/v1/sections/${sectionId}/${mode}`;
      const run = await apiRequest<BackendRunDTO>(endpoint, {
        method: 'POST',
        body: JSON.stringify(mode === 'replay' ? {} : { instruction: instruction || '' }),
      });
      assertSanitizedPayload(run);
      const updatedProject = applyBackendRunDTO(project, run);
      const snap = await fetchLiveQuotaSnapshot();
      return { project: updatedProject, quota: snap.quota, ledger: snap.ledger };
    }
    return (await loadSandboxApi()).regenerateSection(project, sectionId, mode, instruction);
  },

  async activateVersion(project: ProjectRecord, sectionId: string, assetId: string): Promise<ProjectRecord> {
    if (await isLiveBackendEnabled()) {
      await apiRequest(`/api/v1/sections/${sectionId}/versions/${assetId}/activate`, {
        method: 'PATCH',
        body: '{}',
      });
      return {
        ...project,
        sections: project.sections.map((s) => (s.id === sectionId ? { ...s, currentAssetId: assetId } : s)),
      };
    }
    return (await loadSandboxApi()).activateVersion(project, sectionId, assetId);
  },

  async cloneProject(projectId: string): Promise<ProjectRecord | null> {
    if (!(await isLiveBackendEnabled())) return null;
    const detail = await apiRequest<BackendProjectDetail>(`/api/v1/projects/${projectId}/clone`, {
      method: 'POST',
      body: '{}',
    });
    assertSanitizedPayload(detail);
    return this.getProjectDetail(detail.id);
  },

  async deleteProjectCloud(projectId: string): Promise<ProjectRecord[]> {
    if (await isLiveBackendEnabled()) {
      await apiRequest(`/api/v1/projects/${projectId}`, { method: 'DELETE' });
      const uid = getAuthSession().userId;
      const projPage = await apiRequest<{ items: BackendProjectListItem[] }>('/api/v1/projects?page=1&pageSize=50');
      return (projPage.items ?? []).map((item) => fromBackendProjectListItem(item, uid || 'current'));
    }
    return (await loadSandboxApi()).deleteProjectCloud(projectId);
  },

  async refreshSupportGroups(): Promise<SupportGroupItem[]> {
    if (await isLiveBackendEnabled()) {
      const res = await apiRequest<{ items: SupportGroupItem[] }>('/api/v1/support-groups');
      return res.items ?? [];
    }
    return (await loadSandboxApi()).refreshSupportGroups();
  },

  async checkUpdates(): Promise<AppUpdateInfo> {
    if (await isLiveBackendEnabled()) {
      try {
        const platform = detectClientPlatform();
        const res = await apiRawGetJson<BackendTauriUpdateResponse>(
          `/api/v1/app/update/${platform}/${APP_VERSION}`,
        );
        return fromBackendUpdateResponse(res.data, APP_VERSION);
      } catch {
        // Fallback to local check if update endpoint unreachable
      }
    }
    const tauriRes = await tauriBridge.checkUpdates(false);
    return {
      available: tauriRes.available,
      currentVersion: tauriRes.currentVersion || APP_VERSION,
      latestVersion: tauriRes.latestVersion ?? APP_VERSION,
      notes: tauriRes.notes ?? '',
      isForce: tauriRes.isForce,
      pubDate: tauriRes.pubDate ?? undefined,
      installed: tauriRes.installed,
    };
  },
};
