export interface ApiEnvelope<T> {
  code: string;
  message: string;
  data: T;
  requestId: string;
}

export interface PageResult<T> {
  items: T[];
  total: number;
  page?: number;
  pageSize?: number;
}

export interface PageQuery {
  page?: number;
  pageSize?: number;
}

export interface AdminUser {
  id: string;
  username: string;
  role: string;
}

export interface LoginRequest {
  username: string;
  password: string;
}

export interface LoginResponse {
  accessToken: string;
  admin: AdminUser;
}

export interface ProviderHealthSummary {
  id: string;
  name: string;
  poolType: 'llm_vision' | 'image_gen';
  protocol: ProviderProtocol;
  circuitState: CircuitState;
  enabled: boolean;
  p95LatencyMs: number;
  successRate: number;
}

export interface TrendPoint {
  date: string;
  newUsers: number;
  redeemedQuota: number;
  successImages: number;
  failedImages: number;
}

export interface DashboardStats {
  todayNewUsers: number;
  todayRedeemedQuota: number;
  todaySuccessImages: number;
  todayFailedImages: number;
  activeRuns: number;
  ossEphemeralCount: number;
  ossEphemeralBytes: number;
  ossLongTermCount: number;
  providerHealth: ProviderHealthSummary[];
  trend7d: TrendPoint[];
}

export type UserStatus = 'active' | 'disabled';

export interface AppUser {
  id: string;
  phone: string;
  availableQuota: number;
  frozenQuota: number;
  totalGenerated: number;
  status: UserStatus;
  createdAt: string;
  updatedAt: string;
}

export interface UserQuery extends PageQuery {
  phone?: string;
  status?: UserStatus;
}

export interface QuotaAdjustPayload {
  deltaAvailable: number;
  reason: string;
}

export type LedgerChangeType =
  | 'redeem'
  | 'reserve'
  | 'deduct'
  | 'release'
  | 'admin_adjust';

export interface QuotaLedgerItem {
  id: string;
  userId: string;
  userPhone?: string;
  idempotencyKey: string;
  changeType: LedgerChangeType;
  deltaAvailable: number;
  deltaFrozen: number;
  balanceAfter: number;
  frozenAfter: number;
  refType?: string;
  refId?: string;
  description: string;
  createdAt: string;
}

export interface QuotaLedgerQuery extends PageQuery {
  userId?: string;
  phone?: string;
  changeType?: LedgerChangeType;
  startDate?: string;
  endDate?: string;
}

export type PackageStatus = 'active' | 'inactive';

export interface PackageItem {
  id: string;
  name: string;
  displayPriceCents: number;
  quotaAmount: number;
  status: PackageStatus;
  sortOrder: number;
  remark: string;
  createdAt: string;
  updatedAt: string;
}

export interface PackageSavePayload {
  name: string;
  displayPriceCents: number;
  quotaAmount: number;
  status: PackageStatus;
  sortOrder: number;
  remark: string;
}

export type BatchStatus = 'active' | 'voided';
export type RedemptionCodeStatus = 'unused' | 'redeemed' | 'voided';

export interface RedemptionBatch {
  id: string;
  packageId: string;
  packageName?: string;
  batchName: string;
  channelTag: string;
  totalCount: number;
  redeemedCount: number;
  codeExpiresAt?: string | null;
  status: BatchStatus;
  createdBy: string;
  createdAt: string;
}

export interface CreateBatchPayload {
  packageId: string;
  batchName: string;
  channelTag: string;
  count: number;
  codeExpiresAt?: string | null;
}

export interface RedemptionCodeItem {
  id: string;
  batchId: string;
  batchName?: string;
  packageId: string;
  packageName?: string;
  codeMask: string;
  status: RedemptionCodeStatus;
  redeemedBy?: string | null;
  redeemedByPhone?: string | null;
  redeemedAt?: string | null;
  redeemedDevice?: string | null;
  createdAt: string;
}

export interface RedemptionCodeQuery extends PageQuery {
  batchId?: string;
  status?: RedemptionCodeStatus;
  codeMask?: string;
  redeemedPhone?: string;
}

export type RunStatus =
  | 'PENDING'
  | 'RUNNING'
  | 'WAITING_INPUT'
  | 'WAITING_PROMPTS'
  | 'COMPLETED'
  | 'PARTIAL'
  | 'FAILED'
  | 'INTERRUPTED'
  | 'CANCELED';

export type RunType = 'create' | 'recompose' | 'repaint' | 'replay';

export interface GenerationRunItem {
  id: string;
  projectId: string;
  projectName?: string;
  userId: string;
  userPhone?: string;
  runType: RunType;
  status: RunStatus;
  stage: string;
  ruleVersion: number;
  reservedQuota: number;
  deductedQuota: number;
  errorCode?: string | null;
  errorMessage?: string | null;
  leaseUntil?: string | null;
  createdAt: string;
  updatedAt: string;
}

export interface RunQuery extends PageQuery {
  status?: RunStatus;
  runType?: RunType;
  phone?: string;
  projectId?: string;
}

export type PoolType = 'llm_vision' | 'image_gen';

export type ProviderProtocol =
  | 'openai_responses'
  | 'openai_chat'
  | 'anthropic_messages'
  | 'gemini_native'
  | 'gemini_proxy'
  | 'openai_images'
  | 'evolink_tasks';

export type CircuitState = 'CLOSED' | 'OPEN' | 'HALF_OPEN';

export interface AiProviderItem {
  id: string;
  name: string;
  poolType: PoolType;
  protocol: ProviderProtocol;
  baseUrl: string;
  apiKeyMasked?: string;
  modelId: string;
  extraConfig: Record<string, unknown>;
  priority: number;
  weight: number;
  maxConcurrency: number;
  enabled: boolean;
  circuitState: CircuitState;
  circuitOpenUntil?: string | null;
  p95LatencyMs?: number;
  successRate?: number;
  createdAt: string;
  updatedAt: string;
}

export interface AiProviderSavePayload {
  name: string;
  poolType: PoolType;
  protocol: ProviderProtocol;
  baseUrl: string;
  apiKey?: string;
  modelId: string;
  extraConfig: Record<string, unknown>;
  priority: number;
  weight: number;
  maxConcurrency: number;
  enabled: boolean;
}

export type PromptKey =
  | 'grounding'
  | 'analysis'
  | 'planning'
  | 'direction'
  | 'image'
  | 'review'
  | 'composition';

export interface PromptTemplateItem {
  key: PromptKey;
  label?: string;
  content: string;
  defaultContent: string;
  version: number;
  updatedBy?: string | null;
  updatedAt: string;
}

export interface PromptPreviewRequest {
  mode: 'single' | 'composition';
  key?: PromptKey;
  contentOverride?: string;
  sampleTitle?: string;
  sampleSpecs?: string;
  sampleMembers?: string;
}

export interface PromptPreviewResponse {
  assembledPrompt: string;
  sections: Array<{
    title: string;
    content: string;
  }>;
  warnings?: string[];
}

export type AnnouncementLevel = 'info' | 'warning' | 'urgent';
export type AnnouncementDisplayMode = 'banner' | 'modal' | 'inbox';
export type AnnouncementStatus = 'draft' | 'published' | 'offline';

export interface AnnouncementItem {
  id: string;
  title: string;
  bodyMd: string;
  level: AnnouncementLevel;
  displayMode: AnnouncementDisplayMode;
  isPinned: boolean;
  startsAt: string;
  endsAt: string;
  status: AnnouncementStatus;
  createdAt: string;
}

export interface AnnouncementSavePayload {
  title: string;
  bodyMd: string;
  level: AnnouncementLevel;
  displayMode: AnnouncementDisplayMode;
  isPinned: boolean;
  startsAt: string;
  endsAt: string;
  status: AnnouncementStatus;
}

type DesktopTarget = 'windows-x86_64' | 'macos-aarch64' | 'macos-x86_64';
export type ReleasePlatform = DesktopTarget | `gpui-${DesktopTarget}`;
export type ReleaseStatus = 'draft' | 'published';

export interface AppReleaseItem {
  id: string;
  platform: ReleasePlatform;
  version: string;
  minRequiredVersion: string;
  isForce: boolean;
  releaseNotes: string;
  ossObjectKey: string;
  downloadUrl: string;
  ed25519Signature: string;
  status: ReleaseStatus;
  publishedAt: string;
}

export interface AppReleaseSavePayload {
  platform: ReleasePlatform;
  version: string;
  minRequiredVersion: string;
  isForce: boolean;
  releaseNotes: string;
  ossObjectKey: string;
  downloadUrl: string;
  ed25519Signature: string;
  status: ReleaseStatus;
}

export interface ReleaseUploadPresignRequest {
  platform: ReleasePlatform;
  version: string;
  filename: string;
  contentType: string;
  fileSize: number;
}

export interface ReleaseUploadPresignResult {
  objectKey: string;
  uploadUrl: string;
  headers: Record<string, string>;
  downloadUrl: string;
  expiresAt: string;
}

export interface ReleaseUploadResult {
  objectKey: string;
  downloadUrl: string;
  filename: string;
  fileSize: number;
  sha256: string;
  etag: string;
}

export interface ReleaseDownloadInfo {
  exists: boolean;
  objectKey: string;
  downloadUrl: string;
  fileSize: number;
  etag: string;
  contentType: string;
}

export interface TauriUpdateResponse {
  version: string;
  notes: string;
  pub_date: string;
  url: string;
  signature: string;
  isForce: boolean;
  minRequiredVersion: string;
}

export interface ReleaseCheckPreviewRequest {
  platform: ReleasePlatform;
  currentVersion: string;
}

export interface ReleaseCheckPreviewResponse {
  hasUpdate: boolean;
  update: TauriUpdateResponse | null;
}

export type SupportGroupJoinStatus = 'open' | 'full';

export interface SupportGroupItem {
  id: string;
  name: string;
  tag: string;
  description: string;
  joinStatus: SupportGroupJoinStatus;
  qrObjectKey: string;
  qrPublicUrl: string;
  sortOrder: number;
  enabled: boolean;
  updatedAt: string;
}

export interface SupportGroupSavePayload {
  name: string;
  tag: string;
  description: string;
  joinStatus: SupportGroupJoinStatus;
  qrObjectKey: string;
  qrPublicUrl: string;
  sortOrder: number;
  enabled: boolean;
}

export interface UploadQrResult {
  objectKey: string;
  publicUrl: string;
}

export interface AuditLogItem {
  id: string;
  adminId: string;
  adminUsername?: string;
  action: string;
  targetType: string;
  targetId: string;
  detail: Record<string, unknown>;
  createdAt: string;
}

export interface AuditLogQuery extends PageQuery {
  adminUsername?: string;
  action?: string;
  targetType?: string;
  startDate?: string;
  endDate?: string;
}
