export type ThemeMode = 'light' | 'dark' | 'system';

export type ClientPlatform = 'windows-x86_64' | 'macos-aarch64' | 'macos-x86_64';

export type SaleMode = 'regular' | 'multipack' | 'bundle';

export interface BundleMember {
  id: string;
  name: string;
  quantity: number;
  unit: string;
}

export interface OzonProduct {
  title: string;
  specifications: string;
  saleMode: SaleMode;
  saleQuantity: string;
  multipackMember: BundleMember;
  bundleMembers: BundleMember[];
}

export type ReferenceRole =
  | 'same_product'
  | 'detail'
  | 'angle'
  | 'evidence'
  | 'variant'
  | 'bundle_member'
  | 'excluded';

export interface LocalReferenceImage {
  id: string;
  assetId?: string;
  objectKey?: string;
  rawFile?: File;
  fileName: string;
  mimeType: string;
  fileSize: number;
  previewUrl: string;
  sha256?: string;
  role: ReferenceRole;
  variantConfirmed?: boolean;
  memberIds: string[];
  locator?: string;
  isMainAnchor: boolean;
}

export interface AnalysisFact {
  sourceId: string;
  label: string;
  value: string;
}

export interface AnalysisSellingPoint {
  id: string;
  category: string;
  buyerNeed: string;
  feature: string;
  benefit: string;
  priority: 'high' | 'medium' | 'low';
}

export interface OzonAnalysisResult {
  productName: string;
  category: string;
  visibleStructureSummary: string;
  uncertainties: string[];
  facts: AnalysisFact[];
  sellingPoints?: AnalysisSellingPoint[];
  suggestedRoles: Array<{ refId: string; role: ReferenceRole; reason?: string }>;
  reanalyzeCount: number;
  maxReanalyze: number;
}

export type SectionKind = 'HERO' | 'DETAIL';
export type ImageRole = 'catalog_main' | 'catalog_aux' | 'rich_detail';
export type SlotStatus = 'pending' | 'queued' | 'generating' | 'ready' | 'failed';

export interface SectionVersion {
  assetId: string;
  versionNumber: number;
  imageUrl: string;
  localCacheUrl?: string;
  isCached: boolean;
  width: number;
  height: number;
  ratioValid: boolean;
  createdAt: string;
}

export interface ProjectSection {
  id: string;
  orderIndex: number;
  kind: SectionKind;
  imageRole: ImageRole;
  shotRole?: string;
  title: string;
  objective: string;
  buyerQuestion: string;
  editableCopy: string;
  userOverrideNote: string;
  referenceAssetIds: string[];
  referenceFileNames: string[];
  saleQuantityNote: string;
  factsTags: string[];
  status: SlotStatus;
  activeRunId?: string;
  queuePosition?: number;
  failureReason?: string;
  errorNoCharge?: boolean;
  currentAssetId?: string;
  versions: SectionVersion[];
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

export interface WaitingQuestion {
  id: string;
  promptText: string;
  placeholder?: string;
}

export interface ProjectRecord {
  id: string;
  userId: string;
  name: string;
  ozonProduct: OzonProduct;
  references: LocalReferenceImage[];
  userDirection: string;
  heroCount: number;
  detailCount: number;
  advancedMode: boolean;
  analysis: OzonAnalysisResult | null;
  runId?: string;
  runStatus: RunStatus | 'DRAFT';
  queuePosition?: number;
  waitingQuestion?: WaitingQuestion | null;
  contentWarnings?: string[];
  sections: ProjectSection[];
  coverImageUrl?: string;
  isCachedLocally: boolean;
  cachedBytes: number;
  expiresAt: string; // ISO timestamp (created_at + 7 days)
  createdAt: string;
  updatedAt: string;
}

export interface UserProfile {
  id: string;
  phone: string;
  maskedPhone: string;
}

export interface QuotaSummary {
  availableQuota: number;
  frozenQuota: number;
  totalGenerated: number;
}

export type QuotaChangeType = 'redeem' | 'reserve' | 'deduct' | 'release' | 'admin_adjust';

export interface QuotaLedgerItem {
  id: string;
  createdAt: string;
  changeType: QuotaChangeType;
  deltaAvailable: number;
  deltaFrozen: number;
  balanceAfter: number;
  description: string;
  projectName?: string;
  imageIndex?: number;
}

export interface RedeemResult {
  packageName: string;
  addedQuota: number;
  availableQuota: number;
}

export type AnnouncementLevel = 'info' | 'warning' | 'urgent';
export type AnnouncementDisplayMode = 'banner' | 'modal' | 'inbox';

export interface AnnouncementItem {
  id: string;
  title: string;
  bodyMd: string;
  level: AnnouncementLevel;
  displayMode: AnnouncementDisplayMode;
  isPinned: boolean;
  startsAt: string;
  endsAt: string;
}

export interface SupportGroupItem {
  id: string;
  name: string;
  tag: string;
  description: string;
  joinStatus: 'open' | 'full';
  qrPublicUrl: string;
  sortOrder: number;
  updatedAt: string;
}

export interface AppUpdateInfo {
  available: boolean;
  currentVersion: string;
  latestVersion?: string;
  notes?: string;
  isForce: boolean;
  pubDate?: string;
  installed?: boolean;
  downloading?: boolean;
  downloadPercent?: number;
}

export type ActiveRoute =
  | 'studio'
  | 'confirm-copy'
  | 'result'
  | 'library'
  | 'quota'
  | 'settings';
