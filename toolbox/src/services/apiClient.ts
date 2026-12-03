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
  buildPlannedSections,
  formatAuthPhone,
  loadSandboxState,
  sandboxAnalyzeProject,
  sandboxRedeemCode,
  saveSandboxState,
} from '@/services/mockSandbox';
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
  fromBackendAnnouncement,
  fromBackendBriefCache,
  fromBackendLedgerEntry,
  fromBackendProjectDetail,
  fromBackendProjectListItem,
  fromBackendSupportGroup,
  fromBackendUpdateResponse,
  toBackendOzonProduct,
  toBackendOzonReferences,
  type BackendAnnouncement,
  type BackendBriefCacheDTO,
  type BackendLedgerEntry,
  type BackendProjectDetail,
  type BackendProjectListItem,
  type BackendRunDTO,
  type BackendRunEvent,
  type BackendSupportGroup,
  type BackendTauriUpdateResponse,
} from '@/services/apiMappers';
import { makeSvgDataUri, maskPhone } from '@/utils/format';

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
    return { cooldownSeconds: 60 };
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

    if (password.length < 8) {
      throw new Error('手机号或密码错误（密码至少 8 位）');
    }
    const state = loadSandboxState();
    const user = formatAuthPhone(phone);
    saveSandboxState({ ...state, user });
    await tauriBridge.saveTokens({
      userId: user.id,
      accessToken: 'demo-access-token',
      refreshToken: 'demo-refresh-token',
    });
    return { user, accessToken: 'demo-access-token' };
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

    if (smsCode.trim().length !== 6) {
      throw new Error('请输入 6 位阿里云短信验证码');
    }
    const state = loadSandboxState();
    const user = formatAuthPhone(phone);
    const next = {
      ...state,
      user,
      quota: { availableQuota: 0, frozenQuota: 0, totalGenerated: 0 },
      ledger: [],
    };
    saveSandboxState(next);
    await tauriBridge.saveTokens({
      userId: user.id,
      accessToken: 'demo-access-token',
      refreshToken: 'demo-refresh-token',
    });
    return { user, accessToken: 'demo-access-token' };
  },

  async resetPassword(phone: string, smsCode: string, newPassword: string): Promise<void> {
    if (await isLiveBackendEnabled()) {
      await apiRequest('/api/v1/auth/password/reset', {
        method: 'POST',
        body: JSON.stringify({ phone, smsCode, newPassword }),
      });
      return;
    }
    if (smsCode.trim().length !== 6) {
      throw new Error('请输入 6 位短信验证码');
    }
  },

  async changePassword(oldPassword: string, newPassword: string): Promise<void> {
    if (await isLiveBackendEnabled()) {
      await apiRequest('/api/v1/auth/password/change', {
        method: 'POST',
        body: JSON.stringify({ oldPassword, newPassword }),
      });
      return;
    }
    if (!oldPassword || oldPassword === newPassword) {
      throw new Error('新密码不能与原密码相同');
    }
  },

  async logout(): Promise<void> {
    if (await isLiveBackendEnabled()) {
      try {
        await apiRequest('/api/v1/auth/logout', { method: 'POST', body: '{}' });
      } catch {
        // Ignore network errors on logout
      }
      setAuthSession(null);
    }
    await tauriBridge.clearTokens();
    const state = loadSandboxState();
    saveSandboxState({ ...state, user: null });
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
      const [quota, ledgerPage, projPage, annRes, groupRes, updateInfo] = await Promise.all([
        apiRequest<QuotaSummary>('/api/v1/quota/summary'),
        apiRequest<{ items: BackendLedgerEntry[] }>('/api/v1/quota/ledger?page=1&pageSize=50'),
        apiRequest<{ items: BackendProjectListItem[] }>('/api/v1/projects?page=1&pageSize=50'),
        apiRequest<{ items: BackendAnnouncement[] }>('/api/v1/announcements'),
        apiRequest<{ items: BackendSupportGroup[] }>('/api/v1/support-groups'),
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
        quota,
        ledger: (ledgerPage.items ?? []).map(fromBackendLedgerEntry),
        projects,
        announcements: (annRes.items ?? []).map(fromBackendAnnouncement),
        supportGroups: (groupRes.items ?? []).map(fromBackendSupportGroup),
        updateInfo,
      };
    }

    const state = loadSandboxState();
    return {
      quota: state.quota,
      ledger: state.ledger,
      projects: state.projects,
      announcements: state.announcements,
      supportGroups: state.supportGroups,
      updateInfo: state.updateInfo,
    };
  },

  async getProjectDetail(projectId: string): Promise<ProjectRecord | null> {
    if (!(await isLiveBackendEnabled())) {
      return loadSandboxState().projects.find((p) => p.id === projectId) ?? null;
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
      const [quota, ledgerPage] = await Promise.all([
        apiRequest<QuotaSummary>('/api/v1/quota/summary'),
        apiRequest<{ items: BackendLedgerEntry[] }>('/api/v1/quota/ledger?page=1&pageSize=50'),
      ]);
      return {
        result,
        quota,
        ledger: (ledgerPage.items ?? []).map(fromBackendLedgerEntry),
      };
    }

    const state = loadSandboxState();
    const { next, result } = sandboxRedeemCode(state, code);
    saveSandboxState(next);
    return { result, quota: next.quota, ledger: next.ledger };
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

    const state = loadSandboxState();
    const { next, analysis } = sandboxAnalyzeProject(state, project);
    saveSandboxState(next);
    const updated = next.projects.find((p) => p.id === project.id) ?? { ...project, analysis };
    return { analysis, project: updated };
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
      const [quota, ledgerPage] = await Promise.all([
        apiRequest<QuotaSummary>('/api/v1/quota/summary'),
        apiRequest<{ items: BackendLedgerEntry[] }>('/api/v1/quota/ledger?page=1&pageSize=50'),
      ]);
      return {
        project: updatedProject,
        quota,
        ledger: (ledgerPage.items ?? []).map(fromBackendLedgerEntry),
      };
    }

    const state = loadSandboxState();
    const required = project.heroCount + project.detailCount;
    if (state.quota.availableQuota <= 0) {
      throw new Error('ZERO_QUOTA_BLOCKED: 当前可用额度为 0，请先输入兑换码激活额度');
    }
    if (state.quota.availableQuota < required) {
      throw new Error(`QUOTA_INSUFFICIENT: 当前可用 ${state.quota.availableQuota} 张，本次需冻结 ${required} 张`);
    }

    const plannedSections = buildPlannedSections(project);
    const needsWaitingInput =
      project.userDirection.includes('标注') && !project.ozonProduct.specifications.trim();

    const reserveEntry: QuotaLedgerItem = {
      id: `led-res-${Date.now()}`,
      createdAt: new Date().toISOString(),
      changeType: 'reserve',
      deltaAvailable: -required,
      deltaFrozen: required,
      balanceAfter: state.quota.availableQuota - required,
      description: `生图预占冻结（${required}张）`,
      projectName: project.name,
    };

    const updatedProject: ProjectRecord = {
      ...project,
      runId: `run-${Date.now()}`,
      runStatus: needsWaitingInput
        ? 'WAITING_INPUT'
        : project.advancedMode
          ? 'WAITING_PROMPTS'
          : 'RUNNING',
      waitingQuestion: needsWaitingInput
        ? {
            id: 'q-missing-spec',
            promptText: '您要求标注具体参数，但规格资料中未提供准确数值，请补充真实参数或选择按现有信息继续（不编造参数）。',
            placeholder: '例如：保温时长 12 小时 / 材质 304 不锈钢',
          }
        : null,
      sections: plannedSections.map((s) => ({
        ...s,
        status: !needsWaitingInput && !project.advancedMode ? 'generating' : 'pending',
      })),
      updatedAt: new Date().toISOString(),
    };

    const nextQuota: QuotaSummary = {
      availableQuota: state.quota.availableQuota - required,
      frozenQuota: state.quota.frozenQuota + required,
      totalGenerated: state.quota.totalGenerated,
    };

    const exists = state.projects.some((p) => p.id === project.id);
    const projects = exists
      ? state.projects.map((p) => (p.id === project.id ? updatedProject : p))
      : [updatedProject, ...state.projects];

    const next = {
      ...state,
      quota: nextQuota,
      ledger: [reserveEntry, ...state.ledger],
      projects,
    };
    saveSandboxState(next);

    await tauriBridge.projectMirrorUpsert({
      projectId: updatedProject.id,
      userId: updatedProject.userId,
      name: updatedProject.name,
      heroCount: updatedProject.heroCount,
      detailCount: updatedProject.detailCount,
      coverAssetId: updatedProject.sections[0]?.currentAssetId ?? null,
      cloudExpiresAt: Math.floor(new Date(updatedProject.expiresAt).getTime() / 1000),
      syncedAt: Math.floor(Date.now() / 1000),
    });

    return { project: updatedProject, quota: next.quota, ledger: next.ledger };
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
      const [quota, ledgerPage] = await Promise.all([
        apiRequest<QuotaSummary>('/api/v1/quota/summary'),
        apiRequest<{ items: BackendLedgerEntry[] }>('/api/v1/quota/ledger?page=1&pageSize=50'),
      ]);
      return { quota, ledger: (ledgerPage.items ?? []).map(fromBackendLedgerEntry) };
    }
    const s = loadSandboxState();
    return { quota: s.quota, ledger: s.ledger };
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
    if (await isLiveBackendEnabled() && project.runId) {
      const run = await apiRequest<BackendRunDTO>(`/api/v1/runs/${project.runId}/answers`, {
        method: 'POST',
        body: JSON.stringify({ answer: payload.answer || '', skip: Boolean(payload.skip) }),
      });
      assertSanitizedPayload(run);
      return applyBackendRunDTO(project, run);
    }

    const state = loadSandboxState();
    const target = state.projects.find((p) => p.id === project.id) ?? project;
    const extraSpec = payload.answer?.trim()
      ? `${target.ozonProduct.specifications}\n${payload.answer.trim()}`.trim()
      : target.ozonProduct.specifications;

    const updated: ProjectRecord = {
      ...target,
      ozonProduct: { ...target.ozonProduct, specifications: extraSpec },
      waitingQuestion: null,
      runStatus: target.advancedMode ? 'WAITING_PROMPTS' : 'RUNNING',
      sections: target.sections.map((s) => ({
        ...s,
        status: target.advancedMode ? 'pending' : 'generating',
      })),
    };
    saveSandboxState({
      ...state,
      projects: state.projects.map((p) => (p.id === project.id ? updated : p)),
    });
    return updated;
  },

  async confirmAdvancedCopy(
    project: ProjectRecord,
    edits: Array<{ sectionId: string; editableCopy: string; userOverrideNote: string }>,
  ): Promise<ProjectRecord> {
    if (await isLiveBackendEnabled() && project.runId) {
      const run = await apiRequest<BackendRunDTO>(`/api/v1/runs/${project.runId}/confirm-copy`, {
        method: 'POST',
        body: JSON.stringify({ pages: edits }),
      });
      assertSanitizedPayload(run);
      return applyBackendRunDTO(project, run);
    }

    const state = loadSandboxState();
    const target = state.projects.find((p) => p.id === project.id) ?? project;
    const editMap = new Map(edits.map((e) => [e.sectionId, e]));
    const updated: ProjectRecord = {
      ...target,
      runStatus: 'RUNNING',
      sections: target.sections.map((s) => {
        const patch = editMap.get(s.id);
        return {
          ...s,
          editableCopy: patch ? patch.editableCopy : s.editableCopy,
          userOverrideNote: patch ? patch.userOverrideNote : s.userOverrideNote,
          status: 'generating',
        };
      }),
      updatedAt: new Date().toISOString(),
    };

    saveSandboxState({
      ...state,
      projects: state.projects.map((p) => (p.id === project.id ? updated : p)),
    });
    return updated;
  },

  async completeSectionSlot(
    projectId: string,
    sectionId: string,
    simulateFail = false,
  ): Promise<{ project: ProjectRecord; quota: QuotaSummary; ledger: QuotaLedgerItem[] }> {
    const state = loadSandboxState();
    const target = state.projects.find((p) => p.id === projectId);
    if (!target) throw new Error('作品不存在');

    let newQuota = { ...state.quota };
    let newLedger = [...state.ledger];

    const sections = target.sections.map((s) => {
      if (s.id !== sectionId) return s;
      if (simulateFail) {
        if (newQuota.frozenQuota > 0) {
          newQuota = {
            ...newQuota,
            frozenQuota: newQuota.frozenQuota - 1,
            availableQuota: newQuota.availableQuota + 1,
          };
          newLedger = [
            {
              id: `led-rel-${Date.now()}`,
              createdAt: new Date().toISOString(),
              changeType: 'release',
              deltaAvailable: 1,
              deltaFrozen: -1,
              balanceAfter: newQuota.availableQuota,
              description: '单张生图失败退还冻结额度（未扣费）',
              projectName: target.name,
              imageIndex: s.orderIndex + 1,
            },
            ...newLedger,
          ];
        }
        return {
          ...s,
          status: 'failed' as const,
          failureReason: '上游生图通道超时响应，系统已拦截异常',
          errorNoCharge: true,
        };
      }

      const nextVer = s.versions.length + 1;
      const lines = s.editableCopy.split('\n');
      const imgUrl = makeSvgDataUri(
        lines[0] || target.name.toUpperCase(),
        lines[1] || 'Официальный стандарт качества Ozon',
        s.imageRole === 'catalog_main' ? 'ГЛАВНОЕ ФОТО' : `КАДР ${s.orderIndex + 1}`,
        s.orderIndex % 2 === 0
          ? { bg1: '#EFF4FB', bg2: '#D8E6FB', accent: '#1A73E8' }
          : { bg1: '#F4F7FB', bg2: '#E1EFE6', accent: '#137333' },
      );
      const assetId = `ast-${s.id}-v${nextVer}-${Date.now()}`;
      const version = {
        assetId,
        versionNumber: nextVer,
        imageUrl: imgUrl,
        isCached: true,
        width: 900,
        height: 1200,
        ratioValid: true,
        createdAt: new Date().toISOString(),
      };

      if (newQuota.frozenQuota > 0) {
        newQuota = {
          ...newQuota,
          frozenQuota: newQuota.frozenQuota - 1,
          totalGenerated: newQuota.totalGenerated + 1,
        };
        newLedger = [
          {
            id: `led-ded-${Date.now()}`,
            createdAt: new Date().toISOString(),
            changeType: 'deduct',
            deltaAvailable: 0,
            deltaFrozen: -1,
            balanceAfter: newQuota.availableQuota,
            description: '成图落盘 S3 并缓存成功扣费',
            projectName: target.name,
            imageIndex: s.orderIndex + 1,
          },
          ...newLedger,
        ];
      }

      return {
        ...s,
        status: 'ready' as const,
        failureReason: undefined,
        errorNoCharge: false,
        currentAssetId: assetId,
        versions: [...s.versions, version],
      };
    });

    const stillGenerating = sections.some((s) => s.status === 'generating' || s.status === 'pending');
    const hasFailed = sections.some((s) => s.status === 'failed');
    const updated: ProjectRecord = {
      ...target,
      sections,
      coverImageUrl: sections[0]?.versions.at(-1)?.imageUrl ?? target.coverImageUrl,
      isCachedLocally: true,
      cachedBytes: sections.filter((s) => s.versions.length > 0).length * 1_450_000,
      runStatus: stillGenerating ? 'RUNNING' : hasFailed ? 'PARTIAL' : 'COMPLETED',
      updatedAt: new Date().toISOString(),
    };

    const next = {
      ...state,
      quota: newQuota,
      ledger: newLedger,
      projects: state.projects.map((p) => (p.id === projectId ? updated : p)),
    };
    saveSandboxState(next);
    return { project: updated, quota: newQuota, ledger: newLedger };
  },

  async advanceQueuedSectionSlot(projectId: string, sectionId: string): Promise<ProjectRecord | null> {
    const state = loadSandboxState();
    const target = state.projects.find((p) => p.id === projectId);
    if (!target) return null;
    const updated: ProjectRecord = {
      ...target,
      sections: target.sections.map((s) =>
        s.id === sectionId && s.status === 'queued'
          ? { ...s, status: 'generating' as const, queuePosition: undefined }
          : s,
      ),
      updatedAt: new Date().toISOString(),
    };
    saveSandboxState({
      ...state,
      projects: state.projects.map((p) => (p.id === projectId ? updated : p)),
    });
    return updated;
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
      const snap = await this.getQuotaSnapshot();
      return { project: updatedProject, quota: snap.quota, ledger: snap.ledger };
    }

    const state = loadSandboxState();
    const target = state.projects.find((p) => p.id === project.id) ?? project;
    if (Date.now() >= new Date(target.expiresAt).getTime()) {
      throw new Error('PROJECT_READONLY_EXPIRED: 作品已超过 7 天保留期，已转为只读模式');
    }
    if (state.quota.availableQuota < 1) {
      throw new Error('ZERO_QUOTA_BLOCKED: 可用额度不足 1 张，请先使用兑换码激活');
    }

    const nextQuota: QuotaSummary = {
      availableQuota: state.quota.availableQuota - 1,
      frozenQuota: state.quota.frozenQuota + 1,
      totalGenerated: state.quota.totalGenerated,
    };

    const reserveItem: QuotaLedgerItem = {
      id: `led-edit-res-${Date.now()}`,
      createdAt: new Date().toISOString(),
      changeType: 'reserve',
      deltaAvailable: -1,
      deltaFrozen: 1,
      balanceAfter: nextQuota.availableQuota,
      description:
        mode === 'recompose'
          ? '主图换构图预占 1 额度'
          : mode === 'repaint'
            ? `局部修改预占 1 额度 (${instruction?.slice(0, 16) || '微调'})`
            : '原方案重新生成预占 1 额度',
      projectName: target.name,
    };

    const queuedCount = target.sections.filter((s) => s.status === 'queued' || s.status === 'generating').length;
    const updated: ProjectRecord = {
      ...target,
      sections: target.sections.map((s) =>
        s.id === sectionId
          ? {
              ...s,
              status: 'queued' as const,
              activeRunId: `sandbox-refine-${sectionId}-${Date.now()}`,
              queuePosition: queuedCount + 1,
              userOverrideNote: instruction || s.userOverrideNote,
              failureReason: undefined,
            }
          : s,
      ),
      updatedAt: new Date().toISOString(),
    };

    const next = {
      ...state,
      quota: nextQuota,
      ledger: [reserveItem, ...state.ledger],
      projects: state.projects.map((p) => (p.id === project.id ? updated : p)),
    };
    saveSandboxState(next);
    return { project: updated, quota: nextQuota, ledger: next.ledger };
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

    const state = loadSandboxState();
    const target = state.projects.find((p) => p.id === project.id) ?? project;
    const updated: ProjectRecord = {
      ...target,
      sections: target.sections.map((s) => (s.id === sectionId ? { ...s, currentAssetId: assetId } : s)),
    };
    saveSandboxState({
      ...state,
      projects: state.projects.map((p) => (p.id === project.id ? updated : p)),
    });
    return updated;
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
      if (uid) await tauriBridge.projectMirrorDelete(uid, projectId);
      const projPage = await apiRequest<{ items: BackendProjectListItem[] }>('/api/v1/projects?page=1&pageSize=50');
      return (projPage.items ?? []).map((item) => fromBackendProjectListItem(item, uid || 'current'));
    }

    const state = loadSandboxState();
    const projects = state.projects.filter((p) => p.id !== projectId);
    saveSandboxState({ ...state, projects });
    if (state.user) {
      await tauriBridge.projectMirrorDelete(state.user.id, projectId);
    }
    return projects;
  },

  async refreshSupportGroups(): Promise<SupportGroupItem[]> {
    if (await isLiveBackendEnabled()) {
      const res = await apiRequest<{ items: BackendSupportGroup[] }>('/api/v1/support-groups');
      return (res.items ?? []).map(fromBackendSupportGroup);
    }

    const state = loadSandboxState();
    const refreshed = state.supportGroups.map((g) => ({
      ...g,
      qrPublicUrl: `${g.qrPublicUrl.split('?')[0]}?t=${Date.now()}`,
      updatedAt: new Date().toISOString(),
    }));
    saveSandboxState({ ...state, supportGroups: refreshed });
    return refreshed;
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
