import type {
  AiProviderItem,
  AiProviderSavePayload,
  AnnouncementItem,
  AnnouncementSavePayload,
  AppReleaseItem,
  AppReleaseSavePayload,
  AppUser,
  AuditLogItem,
  AuditLogQuery,
  CreateBatchPayload,
  DashboardStats,
  GenerationRunItem,
  LoginRequest,
  LoginResponse,
  PackageItem,
  PackageSavePayload,
  PageQuery,
  PageResult,
  PoolType,
  PromptKey,
  PromptPreviewRequest,
  PromptPreviewResponse,
  PromptTemplateItem,
  QuotaAdjustPayload,
  QuotaLedgerItem,
  QuotaLedgerQuery,
  RedemptionBatch,
  RedemptionCodeItem,
  RedemptionCodeQuery,
  ReleaseCheckPreviewRequest,
  ReleaseCheckPreviewResponse,
  ReleaseDownloadInfo,
  ReleasePlatform,
  ReleaseUploadPresignRequest,
  ReleaseUploadPresignResult,
  ReleaseUploadResult,
  RunQuery,
  SupportGroupItem,
  SupportGroupSavePayload,
  UploadQrResult,
  UserQuery,
  UserStatus,
} from '@/types/admin';
import { isMockModeEnabled } from './authStorage';
import { AdminHttpClient } from './httpClient';
import { mockAdminStore } from './mockAdminApi';

export interface AdminApiClient {
  login(payload: LoginRequest): Promise<LoginResponse>;
  getDashboardStats(): Promise<DashboardStats>;
  listUsers(query?: UserQuery): Promise<PageResult<AppUser>>;
  updateUserStatus(id: string, status: UserStatus): Promise<AppUser>;
  adjustUserQuota(id: string, payload: QuotaAdjustPayload): Promise<AppUser>;
  listQuotaLedger(query?: QuotaLedgerQuery): Promise<PageResult<QuotaLedgerItem>>;
  listPackages(): Promise<PackageItem[]>;
  createPackage(payload: PackageSavePayload): Promise<PackageItem>;
  updatePackage(id: string, payload: PackageSavePayload): Promise<PackageItem>;
  deletePackage(id: string): Promise<void>;
  listRedemptionBatches(query?: PageQuery): Promise<PageResult<RedemptionBatch>>;
  createRedemptionBatch(payload: CreateBatchPayload): Promise<RedemptionBatch>;
  exportRedemptionBatchCsv(id: string): Promise<{ blob: Blob; filename: string }>;
  voidRedemptionBatch(id: string): Promise<void>;
  listRedemptionCodes(query?: RedemptionCodeQuery): Promise<PageResult<RedemptionCodeItem>>;
  voidRedemptionCode(id: string): Promise<void>;
  listRuns(query?: RunQuery): Promise<PageResult<GenerationRunItem>>;
  reconcileRun(id: string): Promise<GenerationRunItem>;
  listProviders(poolType?: PoolType): Promise<AiProviderItem[]>;
  createProvider(payload: AiProviderSavePayload): Promise<AiProviderItem>;
  updateProvider(id: string, payload: Partial<AiProviderSavePayload>): Promise<AiProviderItem>;
  deleteProvider(id: string): Promise<void>;
  resetProviderCircuit(id: string): Promise<AiProviderItem>;
  listPrompts(): Promise<PromptTemplateItem[]>;
  updatePrompt(key: PromptKey, content: string): Promise<PromptTemplateItem>;
  resetPrompt(key: PromptKey): Promise<PromptTemplateItem>;
  previewPrompt(payload: PromptPreviewRequest): Promise<PromptPreviewResponse>;
  listAnnouncements(query?: PageQuery): Promise<PageResult<AnnouncementItem>>;
  createAnnouncement(payload: AnnouncementSavePayload): Promise<AnnouncementItem>;
  updateAnnouncement(id: string, payload: AnnouncementSavePayload): Promise<AnnouncementItem>;
  deleteAnnouncement(id: string): Promise<void>;
  listReleases(platform?: ReleasePlatform): Promise<AppReleaseItem[]>;
  createRelease(payload: AppReleaseSavePayload): Promise<AppReleaseItem>;
  updateRelease(id: string, payload: Partial<AppReleaseSavePayload>): Promise<AppReleaseItem>;
  deleteRelease(id: string): Promise<void>;
  presignReleaseUpload(payload: ReleaseUploadPresignRequest): Promise<ReleaseUploadPresignResult>;
  uploadReleaseArtifact(
    platform: ReleasePlatform,
    version: string,
    file: File,
  ): Promise<ReleaseUploadResult>;
  getReleaseDownloadUrl(id: string): Promise<ReleaseDownloadInfo>;
  previewReleaseCheck(payload: ReleaseCheckPreviewRequest): Promise<ReleaseCheckPreviewResponse>;
  listSupportGroups(): Promise<SupportGroupItem[]>;
  createSupportGroup(payload: SupportGroupSavePayload): Promise<SupportGroupItem>;
  updateSupportGroup(id: string, payload: SupportGroupSavePayload): Promise<SupportGroupItem>;
  deleteSupportGroup(id: string): Promise<void>;
  uploadSupportGroupQr(file: File): Promise<UploadQrResult>;
  listAuditLogs(query?: AuditLogQuery): Promise<PageResult<AuditLogItem>>;
}

function toQueryRecord(query?: object): Record<string, unknown> | undefined {
  return query ? ({ ...query } as Record<string, unknown>) : undefined;
}

export function createHttpAdminApi(http: AdminHttpClient): AdminApiClient {
  return {
    login: (payload) =>
      http.request<LoginResponse>('/auth/login', {
        method: 'POST',
        body: JSON.stringify(payload),
        skipAuth: true,
      }),
    getDashboardStats: () => http.request<DashboardStats>('/dashboard/stats'),
    listUsers: (query) => http.request<PageResult<AppUser>>('/users', { query: toQueryRecord(query) }),
    updateUserStatus: (id, status) =>
      http.request<AppUser>(`/users/${id}/status`, {
        method: 'PATCH',
        body: JSON.stringify({ status }),
      }),
    adjustUserQuota: (id, payload) =>
      http.request<AppUser>(`/users/${id}/quota-adjust`, {
        method: 'POST',
        body: JSON.stringify(payload),
      }),
    listQuotaLedger: (query) =>
      http.request<PageResult<QuotaLedgerItem>>('/quota-ledger', { query: toQueryRecord(query) }),
    listPackages: () => http.request<PackageItem[]>('/packages'),
    createPackage: (payload) =>
      http.request<PackageItem>('/packages', {
        method: 'POST',
        body: JSON.stringify(payload),
      }),
    updatePackage: (id, payload) =>
      http.request<PackageItem>(`/packages/${id}`, {
        method: 'PUT',
        body: JSON.stringify(payload),
      }),
    deletePackage: (id) =>
      http.request<void>(`/packages/${id}`, {
        method: 'DELETE',
      }),
    listRedemptionBatches: (query) =>
      http.request<PageResult<RedemptionBatch>>('/redemption-batches', { query: toQueryRecord(query) }),
    createRedemptionBatch: (payload) =>
      http.request<RedemptionBatch>('/redemption-batches', {
        method: 'POST',
        body: JSON.stringify(payload),
      }),
    exportRedemptionBatchCsv: (id) =>
      http.downloadBlob(`/redemption-batches/${id}/export`, { method: 'GET' }),
    voidRedemptionBatch: (id) =>
      http.request<void>(`/redemption-batches/${id}/void`, {
        method: 'POST',
      }),
    listRedemptionCodes: (query) =>
      http.request<PageResult<RedemptionCodeItem>>('/redemption-codes', { query: toQueryRecord(query) }),
    voidRedemptionCode: (id) =>
      http.request<void>(`/redemption-codes/${id}/void`, {
        method: 'POST',
      }),
    listRuns: (query) => http.request<PageResult<GenerationRunItem>>('/runs', { query: toQueryRecord(query) }),
    reconcileRun: (id) =>
      http.request<GenerationRunItem>(`/runs/${id}/reconcile`, {
        method: 'POST',
      }),
    listProviders: (poolType) =>
      http.request<AiProviderItem[]>('/providers', {
        query: poolType ? { poolType } : undefined,
      }),
    createProvider: (payload) =>
      http.request<AiProviderItem>('/providers', {
        method: 'POST',
        body: JSON.stringify(payload),
      }),
    updateProvider: (id, payload) =>
      http.request<AiProviderItem>(`/providers/${id}`, {
        method: 'PUT',
        body: JSON.stringify(payload),
      }),
    deleteProvider: (id) =>
      http.request<void>(`/providers/${id}`, {
        method: 'DELETE',
      }),
    resetProviderCircuit: (id) =>
      http.request<AiProviderItem>(`/providers/${id}/circuit-reset`, {
        method: 'POST',
      }),
    listPrompts: () => http.request<PromptTemplateItem[]>('/prompts'),
    updatePrompt: (key, content) =>
      http.request<PromptTemplateItem>(`/prompts/${key}`, {
        method: 'PUT',
        body: JSON.stringify({ content }),
      }),
    resetPrompt: (key) =>
      http.request<PromptTemplateItem>(`/prompts/${key}/reset`, {
        method: 'POST',
      }),
    previewPrompt: (payload) =>
      http.request<PromptPreviewResponse>('/prompts/preview', {
        method: 'POST',
        body: JSON.stringify(payload),
      }),
    listAnnouncements: (query) =>
      http.request<PageResult<AnnouncementItem>>('/announcements', { query: toQueryRecord(query) }),
    createAnnouncement: (payload) =>
      http.request<AnnouncementItem>('/announcements', {
        method: 'POST',
        body: JSON.stringify(payload),
      }),
    updateAnnouncement: (id, payload) =>
      http.request<AnnouncementItem>(`/announcements/${id}`, {
        method: 'PUT',
        body: JSON.stringify(payload),
      }),
    deleteAnnouncement: (id) =>
      http.request<void>(`/announcements/${id}`, {
        method: 'DELETE',
      }),
    listReleases: (platform) =>
      http.request<AppReleaseItem[]>('/releases', {
        query: platform ? { platform } : undefined,
      }),
    createRelease: (payload) =>
      http.request<AppReleaseItem>('/releases', {
        method: 'POST',
        body: JSON.stringify(payload),
      }),
    updateRelease: (id, payload) =>
      http.request<AppReleaseItem>(`/releases/${id}`, {
        method: 'PUT',
        body: JSON.stringify(payload),
      }),
    deleteRelease: (id) =>
      http.request<void>(`/releases/${id}`, {
        method: 'DELETE',
      }),
    presignReleaseUpload: (payload) =>
      http.request<ReleaseUploadPresignResult>('/releases/upload-presign', {
        method: 'POST',
        body: JSON.stringify(payload),
      }),
    uploadReleaseArtifact: (platform, version, file) => {
      const formData = new FormData();
      formData.append('platform', platform);
      formData.append('version', version);
      formData.append('file', file);
      return http.request<ReleaseUploadResult>('/releases/upload', {
        method: 'POST',
        body: formData,
      });
    },
    getReleaseDownloadUrl: (id) =>
      http.request<ReleaseDownloadInfo>(`/releases/${id}/download-url`),
    previewReleaseCheck: (payload) =>
      http.request<ReleaseCheckPreviewResponse>('/releases/check-preview', {
        method: 'POST',
        body: JSON.stringify(payload),
      }),
    listSupportGroups: () => http.request<SupportGroupItem[]>('/support-groups'),
    createSupportGroup: (payload) =>
      http.request<SupportGroupItem>('/support-groups', {
        method: 'POST',
        body: JSON.stringify(payload),
      }),
    updateSupportGroup: (id, payload) =>
      http.request<SupportGroupItem>(`/support-groups/${id}`, {
        method: 'PUT',
        body: JSON.stringify(payload),
      }),
    deleteSupportGroup: (id) =>
      http.request<void>(`/support-groups/${id}`, {
        method: 'DELETE',
      }),
    uploadSupportGroupQr: (file) => {
      const formData = new FormData();
      formData.append('file', file);
      return http.request<UploadQrResult>('/support-groups/upload-qr', {
        method: 'POST',
        body: formData,
      });
    },
    listAuditLogs: (query) =>
      http.request<PageResult<AuditLogItem>>('/audit-logs', { query: toQueryRecord(query) }),
  };
}

const defaultHttpApi = createHttpAdminApi(new AdminHttpClient());

function resolveClient(): AdminApiClient {
  return isMockModeEnabled() ? mockAdminStore : defaultHttpApi;
}

export const adminApi: AdminApiClient = {
  login: (...args) => resolveClient().login(...args),
  getDashboardStats: (...args) => resolveClient().getDashboardStats(...args),
  listUsers: (...args) => resolveClient().listUsers(...args),
  updateUserStatus: (...args) => resolveClient().updateUserStatus(...args),
  adjustUserQuota: (...args) => resolveClient().adjustUserQuota(...args),
  listQuotaLedger: (...args) => resolveClient().listQuotaLedger(...args),
  listPackages: (...args) => resolveClient().listPackages(...args),
  createPackage: (...args) => resolveClient().createPackage(...args),
  updatePackage: (...args) => resolveClient().updatePackage(...args),
  deletePackage: (...args) => resolveClient().deletePackage(...args),
  listRedemptionBatches: (...args) => resolveClient().listRedemptionBatches(...args),
  createRedemptionBatch: (...args) => resolveClient().createRedemptionBatch(...args),
  exportRedemptionBatchCsv: (...args) => resolveClient().exportRedemptionBatchCsv(...args),
  voidRedemptionBatch: (...args) => resolveClient().voidRedemptionBatch(...args),
  listRedemptionCodes: (...args) => resolveClient().listRedemptionCodes(...args),
  voidRedemptionCode: (...args) => resolveClient().voidRedemptionCode(...args),
  listRuns: (...args) => resolveClient().listRuns(...args),
  reconcileRun: (...args) => resolveClient().reconcileRun(...args),
  listProviders: (...args) => resolveClient().listProviders(...args),
  createProvider: (...args) => resolveClient().createProvider(...args),
  updateProvider: (...args) => resolveClient().updateProvider(...args),
  deleteProvider: (...args) => resolveClient().deleteProvider(...args),
  resetProviderCircuit: (...args) => resolveClient().resetProviderCircuit(...args),
  listPrompts: (...args) => resolveClient().listPrompts(...args),
  updatePrompt: (...args) => resolveClient().updatePrompt(...args),
  resetPrompt: (...args) => resolveClient().resetPrompt(...args),
  previewPrompt: (...args) => resolveClient().previewPrompt(...args),
  listAnnouncements: (...args) => resolveClient().listAnnouncements(...args),
  createAnnouncement: (...args) => resolveClient().createAnnouncement(...args),
  updateAnnouncement: (...args) => resolveClient().updateAnnouncement(...args),
  deleteAnnouncement: (...args) => resolveClient().deleteAnnouncement(...args),
  listReleases: (...args) => resolveClient().listReleases(...args),
  createRelease: (...args) => resolveClient().createRelease(...args),
  updateRelease: (...args) => resolveClient().updateRelease(...args),
  deleteRelease: (...args) => resolveClient().deleteRelease(...args),
  presignReleaseUpload: (...args) => resolveClient().presignReleaseUpload(...args),
  uploadReleaseArtifact: (...args) => resolveClient().uploadReleaseArtifact(...args),
  getReleaseDownloadUrl: (...args) => resolveClient().getReleaseDownloadUrl(...args),
  previewReleaseCheck: (...args) => resolveClient().previewReleaseCheck(...args),
  listSupportGroups: (...args) => resolveClient().listSupportGroups(...args),
  createSupportGroup: (...args) => resolveClient().createSupportGroup(...args),
  updateSupportGroup: (...args) => resolveClient().updateSupportGroup(...args),
  deleteSupportGroup: (...args) => resolveClient().deleteSupportGroup(...args),
  uploadSupportGroupQr: (...args) => resolveClient().uploadSupportGroupQr(...args),
  listAuditLogs: (...args) => resolveClient().listAuditLogs(...args),
};
