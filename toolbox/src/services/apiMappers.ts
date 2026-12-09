import type {
  AnalysisFact,
  AnnouncementItem,
  AnnouncementLevel,
  AnnouncementDisplayMode,
  AppUpdateInfo,
  LocalReferenceImage,
  OzonAnalysisResult,
  OzonProduct,
  ProjectRecord,
  ProjectSection,
  QuotaChangeType,
  QuotaLedgerItem,
  ReferenceRole,
  RunStatus,
  SectionVersion,
  SupportGroupItem,
} from '@/types/domain';
import { findForbiddenTechnicalLeak } from '@/utils/validation';

export interface BackendOzonMember {
  id: string;
  name: string;
  quantity: number;
  unit: string;
}

export interface BackendOzonProduct {
  title: string;
  attributes: string;
  saleQuantity: string;
  composition?: {
    kind: 'multipack' | 'bundle';
    members: BackendOzonMember[];
  } | null;
}

export interface BackendOzonReference {
  assetId: string;
  role: string;
  reason?: string;
  variantConfirmed?: boolean;
  memberIds?: string[];
  locator?: string;
}

export interface BackendBriefCacheDTO {
  productName: string;
  category: string;
  uncertainties?: string[];
  ozonAnalysis?: {
    identity?: string;
    references?: BackendOzonReference[];
    facts?: Array<{
      id?: string;
      claim: string;
      sourceId: string;
      kind?: string;
    }>;
    sellingPoints?: Array<{
      id: string;
      category: string;
      buyerNeed: string;
      feature: string;
      benefit: string;
      priority: 'high' | 'medium' | 'low';
    }>;
  } | null;
}

export interface BackendAssetDTO {
  id: string;
  projectId: string;
  sectionId?: string | null;
  runId?: string | null;
  kind: 'source_main' | 'source_ref' | 'generated';
  sortOrder: number;
  versionNumber: number;
  isActive: boolean;
  fileName: string;
  mimeType: string;
  fileSize: number;
  width: number;
  height: number;
  ratioValid: boolean;
  expiresAt: string;
  createdAt: string;
}

export interface BackendSectionDTO {
  id: string;
  orderIndex: number;
  kind: 'HERO' | 'DETAIL';
  imageRole: 'catalog_main' | 'catalog_aux' | 'rich_detail';
  shotRole?: string;
  title: string;
  objective: string;
  buyerQuestion: string;
  editableCopy: string;
  userOverrideNote: string;
  referenceAssetIds: string[];
  currentAssetId?: string | null;
  versions?: BackendAssetDTO[];
}

export interface BackendProjectListItem {
  id: string;
  name: string;
  heroCount: number;
  detailCount: number;
  advancedMode: boolean;
  coverAssetId?: string | null;
  isReadonly: boolean;
  remainingDays: number;
  expiresAt: string;
  createdAt: string;
  updatedAt: string;
}

export interface BackendProjectDetail {
  id: string;
  name: string;
  ozonProduct: BackendOzonProduct;
  ozonReferences: BackendOzonReference[];
  userDirection: string;
  heroCount: number;
  detailCount: number;
  advancedMode: boolean;
  briefCache?: BackendBriefCacheDTO | null;
  reanalyzeCount: number;
  isReadonly: boolean;
  remainingDays: number;
  expiresAt: string;
  createdAt: string;
  updatedAt: string;
  sections: BackendSectionDTO[];
  assets: BackendAssetDTO[];
}

export interface BackendSectionProgressDTO {
  sectionId: string;
  orderIndex: number;
  kind: 'HERO' | 'DETAIL';
  imageRole: 'catalog_main' | 'catalog_aux' | 'rich_detail';
  title: string;
  state: string;
  assetId?: string | null;
  downloadUrl?: string;
  width?: number;
  height?: number;
  ratioValid?: boolean;
  error?: string;
  noCharge?: boolean;
}

export interface BackendRunDTO {
  id: string;
  projectId: string;
  runType?: 'create' | 'recompose' | 'repaint' | 'replay';
  targetSectionId?: string | null;
  status: RunStatus;
  stage: string;
  queuePosition?: number;
  errorCode?: string;
  errorMessage?: string;
  missingFields?: Array<{ field: string; question: string; blocking: boolean }>;
  contentWarnings?: string[];
  sections?: BackendSectionDTO[];
  images: BackendSectionProgressDTO[];
  createdAt: string;
  updatedAt: string;
}

export interface BackendRunEvent {
  type: 'stage_changed' | 'image_ready' | 'image_failed' | 'run_waiting' | 'run_completed';
  runId: string;
  status: RunStatus;
  stage: string;
  sectionId?: string;
  assetId?: string;
  downloadUrl?: string;
  width?: number;
  height?: number;
  ratioValid?: boolean;
  error?: string;
  noCharge?: boolean;
  timestamp: string;
}

export interface BackendLedgerEntry {
  id: string;
  createdAt: string;
  changeType: QuotaChangeType;
  deltaAvailable: number;
  deltaFrozen: number;
  balanceAfter: number;
  description: string;
}

export interface BackendAnnouncement {
  id: string;
  title: string;
  bodyMd: string;
  level: AnnouncementLevel;
  displayMode: AnnouncementDisplayMode;
  isPinned: boolean;
  startsAt: string;
  endsAt: string;
}

export interface BackendSupportGroup {
  id: string;
  name: string;
  tag: string;
  description: string;
  joinStatus: 'open' | 'full';
  qrPublicUrl: string;
  sortOrder: number;
  updatedAt: string;
}

export interface BackendTauriUpdateResponse {
  version: string;
  notes: string;
  pub_date: string;
  url: string;
  signature: string;
  isForce: boolean;
  minRequiredVersion: string;
}

export interface BackendRefineResult {
  sectionId: string;
  asset: BackendAssetDTO;
  downloadUrl: string;
}

export function toBackendOzonProduct(p: OzonProduct): BackendOzonProduct {
  if (p.saleMode === 'multipack') {
    return {
      title: p.title,
      attributes: p.specifications,
      saleQuantity: `${p.multipackMember.quantity}${p.multipackMember.unit}`,
      composition: {
        kind: 'multipack',
        members: [p.multipackMember],
      },
    };
  }
  if (p.saleMode === 'bundle') {
    return {
      title: p.title,
      attributes: p.specifications,
      saleQuantity: '1套',
      composition: {
        kind: 'bundle',
        members: p.bundleMembers,
      },
    };
  }
  return {
    title: p.title,
    attributes: p.specifications,
    saleQuantity: p.saleQuantity,
  };
}

export function fromBackendOzonProduct(dto: BackendOzonProduct): OzonProduct {
  const defaultMulti = { id: 'm-1', name: '', quantity: 2, unit: '件' };
  const defaultBundle = [
    { id: 'b-1', name: '', quantity: 1, unit: '件' },
    { id: 'b-2', name: '', quantity: 1, unit: '件' },
  ];

  const kind = dto.composition?.kind;
  const members = dto.composition?.members ?? [];

  return {
    title: dto.title || '',
    specifications: dto.attributes || '',
    saleMode: kind === 'multipack' ? 'multipack' : kind === 'bundle' ? 'bundle' : 'regular',
    saleQuantity: dto.saleQuantity || '',
    multipackMember: kind === 'multipack' && members[0] ? members[0] : defaultMulti,
    bundleMembers: kind === 'bundle' && members.length >= 2 ? members : defaultBundle,
  };
}

export function toBackendOzonReferences(refs: LocalReferenceImage[]): BackendOzonReference[] {
  return refs
    .filter((r) => Boolean(r.assetId || r.id))
    .map((r) => ({
      assetId: r.assetId || r.id,
      role: r.isMainAnchor ? 'same_product' : r.role,
      reason: '',
      variantConfirmed: Boolean(r.variantConfirmed),
      memberIds: r.memberIds,
      locator: r.locator,
    }));
}

export function fromBackendBriefCache(
  brief: BackendBriefCacheDTO | null | undefined,
  reanalyzeCount: number,
): OzonAnalysisResult | null {
  if (!brief) return null;
  const facts: AnalysisFact[] = (brief.ozonAnalysis?.facts ?? []).map((f) => ({
    sourceId: f.sourceId || 'spec',
    label: f.kind || '事实',
    value: f.claim,
  }));

  return {
    productName: brief.productName,
    category: brief.category,
    visibleStructureSummary: brief.ozonAnalysis?.identity || `${brief.productName} (${brief.category})`,
    uncertainties: brief.uncertainties ?? [],
    facts,
    sellingPoints: (brief.ozonAnalysis?.sellingPoints ?? []).map((sp) => ({
      id: sp.id,
      category: sp.category,
      buyerNeed: sp.buyerNeed,
      feature: sp.feature,
      benefit: sp.benefit,
      priority: sp.priority,
    })),
    suggestedRoles: (brief.ozonAnalysis?.references ?? []).map((r) => ({
      refId: r.assetId,
      role: r.role as ReferenceRole,
      reason: r.reason,
    })),
    reanalyzeCount,
    maxReanalyze: 3,
  };
}

export function mapBackendSection(
  sec: BackendSectionDTO,
  urlMap: Record<string, string>,
  saleQuantityNote: string,
  refNameMap: Map<string, string>,
): ProjectSection {
  const versions: SectionVersion[] = (sec.versions ?? []).map((v) => ({
    assetId: v.id,
    versionNumber: v.versionNumber,
    imageUrl: urlMap[v.id] || '',
    isCached: Boolean(urlMap[v.id]),
    width: v.width || 900,
    height: v.height || 1200,
    ratioValid: v.ratioValid,
    createdAt: v.createdAt,
  }));

  const refNames = (sec.referenceAssetIds ?? [])
    .map((id) => refNameMap.get(id))
    .filter((n): n is string => Boolean(n));

  return {
    id: sec.id,
    orderIndex: sec.orderIndex,
    kind: sec.kind,
    imageRole: sec.imageRole,
    shotRole: sec.shotRole,
    title: sec.title,
    objective: sec.objective,
    buyerQuestion: sec.buyerQuestion,
    editableCopy: sec.editableCopy,
    userOverrideNote: sec.userOverrideNote,
    referenceAssetIds: sec.referenceAssetIds ?? [],
    referenceFileNames: refNames,
    saleQuantityNote: saleQuantityNote || '按商品资料核验',
    factsTags: ['Ozon 3:4', 'Стандарт', 'ru-RU'],
    status: versions.length > 0 ? 'ready' : 'pending',
    currentAssetId: sec.currentAssetId ?? versions.at(-1)?.assetId,
    versions,
  };
}

export function fromBackendProjectDetail(
  dto: BackendProjectDetail,
  userId: string,
  urlMap: Record<string, string>,
): ProjectRecord {
  const refMetaMap = new Map((dto.ozonReferences ?? []).map((r) => [r.assetId, r]));
  const refAssets = (dto.assets ?? []).filter((a) => a.kind === 'source_main' || a.kind === 'source_ref');
  const refNameMap = new Map(refAssets.map((a) => [a.id, a.fileName]));

  const references: LocalReferenceImage[] = refAssets.map((a, idx) => {
    const meta = refMetaMap.get(a.id);
    const isMain = a.kind === 'source_main' || idx === 0;
    return {
      id: a.id,
      assetId: a.id,
      fileName: a.fileName,
      mimeType: a.mimeType,
      fileSize: a.fileSize,
      previewUrl: urlMap[a.id] || '',
      role: (meta?.role as ReferenceRole) || (isMain ? 'same_product' : 'detail'),
      variantConfirmed: meta?.variantConfirmed,
      memberIds: meta?.memberIds ?? [],
      locator: meta?.locator,
      isMainAnchor: isMain,
    };
  });

  const sections = (dto.sections ?? []).map((sec) =>
    mapBackendSection(sec, urlMap, dto.ozonProduct?.saleQuantity || '', refNameMap),
  );

  const coverAssetId = sections[0]?.currentAssetId || sections[0]?.versions.at(-1)?.assetId;
  const cachedBytes = (dto.assets ?? [])
    .filter((a) => a.kind === 'generated' && Boolean(urlMap[a.id]))
    .reduce((sum, a) => sum + a.fileSize, 0);

  return {
    id: dto.id,
    userId,
    name: dto.name,
    ozonProduct: fromBackendOzonProduct(dto.ozonProduct),
    references,
    userDirection: dto.userDirection || '',
    heroCount: dto.heroCount,
    detailCount: dto.detailCount,
    advancedMode: dto.advancedMode,
    analysis: fromBackendBriefCache(dto.briefCache, dto.reanalyzeCount),
    runStatus: sections.length > 0 ? 'COMPLETED' : 'DRAFT',
    sections,
    coverImageUrl: (coverAssetId && urlMap[coverAssetId]) || references[0]?.previewUrl,
    isCachedLocally: cachedBytes > 0,
    cachedBytes,
    expiresAt: dto.expiresAt,
    createdAt: dto.createdAt,
    updatedAt: dto.updatedAt,
  };
}

export function fromBackendProjectListItem(
  item: BackendProjectListItem,
  userId: string,
  coverUrl?: string,
): ProjectRecord {
  return {
    id: item.id,
    userId,
    name: item.name,
    ozonProduct: {
      title: item.name,
      specifications: '',
      saleMode: 'regular',
      saleQuantity: '',
      multipackMember: { id: 'm-1', name: '', quantity: 2, unit: '件' },
      bundleMembers: [
        { id: 'b-1', name: '', quantity: 1, unit: '件' },
        { id: 'b-2', name: '', quantity: 1, unit: '件' },
      ],
    },
    references: [],
    userDirection: '',
    heroCount: item.heroCount,
    detailCount: item.detailCount,
    advancedMode: item.advancedMode,
    analysis: null,
    runStatus: 'COMPLETED',
    sections: [],
    coverImageUrl: coverUrl,
    isCachedLocally: Boolean(coverUrl),
    cachedBytes: coverUrl ? 1_200_000 : 0,
    expiresAt: item.expiresAt,
    createdAt: item.createdAt,
    updatedAt: item.updatedAt,
  };
}

export function applyBackendRunDTO(project: ProjectRecord, run: BackendRunDTO): ProjectRecord {
  const isRefine = Boolean(run.runType && run.runType !== 'create');
  if (isRefine) {
    const targetSecId = run.targetSectionId || run.images[0]?.sectionId;
    const im = run.images.find((item) => item.sectionId === targetSecId) ?? run.images[0];
    const sections = project.sections.map((sec) => {
      if (sec.id !== targetSecId) return sec;
      const nextVersions = [...sec.versions];
      if (im?.assetId && im.downloadUrl && !nextVersions.some((v) => v.assetId === im.assetId)) {
        nextVersions.push({
          assetId: im.assetId,
          versionNumber: nextVersions.length + 1,
          imageUrl: im.downloadUrl,
          isCached: true,
          width: im.width || 900,
          height: im.height || 1200,
          ratioValid: im.ratioValid ?? true,
          createdAt: run.updatedAt,
        });
      }
      const isQueued = run.status === 'PENDING';
      const isRunning = run.status === 'RUNNING';
      const isFailed =
        run.status === 'FAILED' || run.status === 'CANCELED' || im?.state?.toLowerCase() === 'failed';
      const nextStatus: ProjectSection['status'] = im?.assetId
        ? 'ready'
        : isFailed
          ? 'failed'
          : isQueued
            ? 'queued'
            : isRunning
              ? 'generating'
              : sec.status;
      const isActive = nextStatus === 'queued' || nextStatus === 'generating';
      return {
        ...sec,
        status: nextStatus,
        activeRunId: isActive ? run.id : undefined,
        queuePosition: isQueued ? run.queuePosition || 1 : undefined,
        failureReason: isFailed ? im?.error || run.errorMessage || '生成失败' : undefined,
        errorNoCharge: isFailed ? (im?.noCharge ?? true) : false,
        currentAssetId: im?.assetId ?? sec.currentAssetId,
        versions: nextVersions,
      };
    });
    return {
      ...project,
      sections,
      coverImageUrl: sections[0]?.versions.at(-1)?.imageUrl ?? project.coverImageUrl,
      updatedAt: run.updatedAt,
    };
  }

  const refNameMap = new Map(project.references.map((r) => [r.assetId || r.id, r.fileName]));
  const baseSections: ProjectSection[] =
    run.sections && run.sections.length > 0
      ? run.sections.map((sec) =>
          mapBackendSection(sec, {}, project.ozonProduct.saleQuantity, refNameMap),
        )
      : project.sections.length > 0
        ? project.sections
        : run.images.map((im) => ({
            id: im.sectionId,
            orderIndex: im.orderIndex,
            kind: im.kind,
            imageRole: im.imageRole,
            title: im.title,
            objective: '',
            buyerQuestion: '',
            editableCopy: '',
            userOverrideNote: '',
            referenceAssetIds: [],
            referenceFileNames: [],
            saleQuantityNote: project.ozonProduct.saleQuantity || '按商品资料核验',
            factsTags: ['Ozon 3:4', 'ru-RU'],
            status: 'pending',
            versions: [],
          }));

  const progressMap = new Map(run.images.map((im) => [im.sectionId, im]));
  const mergedSections: ProjectSection[] = baseSections.map((sec) => {
    const im = progressMap.get(sec.id);
    if (!im) {
      return run.status === 'PENDING' && sec.status === 'pending'
        ? { ...sec, status: 'queued' as const }
        : sec;
    }

    const stateLower = im.state.toLowerCase();
    const status: ProjectSection['status'] =
      stateLower === 'ready' || stateLower === 'completed' || stateLower === 'generated'
        ? 'ready'
        : stateLower === 'failed'
          ? 'failed'
          : stateLower === 'generating' || stateLower === 'running'
            ? 'generating'
            : run.status === 'PENDING'
              ? 'queued'
              : sec.status;

    const nextVersions = [...sec.versions];
    if (im.assetId && im.downloadUrl && !nextVersions.some((v) => v.assetId === im.assetId)) {
      nextVersions.push({
        assetId: im.assetId,
        versionNumber: nextVersions.length + 1,
        imageUrl: im.downloadUrl,
        isCached: true,
        width: im.width || 900,
        height: im.height || 1200,
        ratioValid: im.ratioValid ?? true,
        createdAt: run.updatedAt,
      });
    }

    return {
      ...sec,
      status,
      activeRunId: undefined,
      queuePosition: undefined,
      failureReason: im.error,
      errorNoCharge: im.noCharge,
      currentAssetId: im.assetId ?? sec.currentAssetId,
      versions: nextVersions,
    };
  });

  const firstField = run.missingFields?.[0];
  return {
    ...project,
    runId: run.id,
    runStatus: run.status,
    queuePosition: run.status === 'PENDING' ? run.queuePosition : undefined,
    waitingQuestion: firstField
      ? { id: firstField.field, promptText: firstField.question }
      : null,
    contentWarnings: run.contentWarnings ?? project.contentWarnings,
    sections: mergedSections,
    coverImageUrl:
      mergedSections[0]?.versions.at(-1)?.imageUrl ?? project.coverImageUrl,
    updatedAt: run.updatedAt,
  };
}

export function applyBackendRunEvent(project: ProjectRecord, ev: BackendRunEvent): ProjectRecord {
  const sections = project.sections.map((sec) => {
    const matchBySection = Boolean(ev.sectionId && sec.id === ev.sectionId);
    const matchByRun = Boolean(sec.activeRunId && sec.activeRunId === ev.runId);
    if (!matchBySection && !matchByRun) return sec;

    if (ev.type === 'stage_changed' && ev.status === 'RUNNING') {
      return {
        ...sec,
        status: 'generating' as const,
        queuePosition: undefined,
      };
    }
    if (ev.type === 'image_ready' && ev.assetId) {
      const nextVersions = [...sec.versions];
      if (!nextVersions.some((v) => v.assetId === ev.assetId)) {
        nextVersions.push({
          assetId: ev.assetId,
          versionNumber: nextVersions.length + 1,
          imageUrl: ev.downloadUrl || '',
          isCached: Boolean(ev.downloadUrl),
          width: ev.width || 900,
          height: ev.height || 1200,
          ratioValid: ev.ratioValid ?? true,
          createdAt: ev.timestamp,
        });
      }
      return {
        ...sec,
        status: 'ready' as const,
        activeRunId: undefined,
        queuePosition: undefined,
        failureReason: undefined,
        errorNoCharge: false,
        currentAssetId: ev.assetId,
        versions: nextVersions,
      };
    }
    if (ev.type === 'image_failed') {
      return {
        ...sec,
        status: 'failed' as const,
        activeRunId: undefined,
        queuePosition: undefined,
        failureReason: ev.error || '上游生图通道暂不可用',
        errorNoCharge: ev.noCharge ?? true,
      };
    }
    if (ev.type === 'run_completed' && matchByRun) {
      const isErr = ev.status === 'FAILED' || ev.status === 'CANCELED';
      return {
        ...sec,
        status: isErr ? ('failed' as const) : sec.status === 'queued' || sec.status === 'generating' ? ('ready' as const) : sec.status,
        activeRunId: undefined,
        queuePosition: undefined,
        failureReason: isErr ? ev.error || '生成失败' : sec.failureReason,
        errorNoCharge: isErr ? (ev.noCharge ?? true) : sec.errorNoCharge,
      };
    }
    return sec;
  });

  const isProjectRun = !project.runId || ev.runId === project.runId;
  return {
    ...project,
    runStatus: isProjectRun ? ev.status || project.runStatus : project.runStatus,
    queuePosition: isProjectRun && ev.status !== 'PENDING' ? undefined : project.queuePosition,
    sections,
    coverImageUrl: sections[0]?.versions.at(-1)?.imageUrl ?? project.coverImageUrl,
    isCachedLocally: sections.some((s) => s.versions.some((v) => v.isCached)) || project.isCachedLocally,
    updatedAt: ev.timestamp || project.updatedAt,
  };
}

export function applyBackendRefineResult(
  project: ProjectRecord,
  res: BackendRefineResult,
): ProjectRecord {
  const sections = project.sections.map((sec) => {
    if (sec.id !== res.sectionId) return sec;
    const nextVersions = [...sec.versions];
    if (!nextVersions.some((v) => v.assetId === res.asset.id)) {
      nextVersions.push({
        assetId: res.asset.id,
        versionNumber: res.asset.versionNumber || nextVersions.length + 1,
        imageUrl: res.downloadUrl,
        isCached: Boolean(res.downloadUrl),
        width: res.asset.width || 900,
        height: res.asset.height || 1200,
        ratioValid: res.asset.ratioValid ?? true,
        createdAt: res.asset.createdAt || new Date().toISOString(),
      });
    }
    return {
      ...sec,
      status: 'ready' as const,
      failureReason: undefined,
      errorNoCharge: false,
      currentAssetId: res.asset.id,
      versions: nextVersions,
    };
  });

  return {
    ...project,
    sections,
    coverImageUrl: sections[0]?.versions.at(-1)?.imageUrl ?? project.coverImageUrl,
    isCachedLocally: true,
    updatedAt: new Date().toISOString(),
  };
}

export function shouldSubscribeLiveRun(
  runStatus: ProjectRecord['runStatus'] | undefined,
  live: boolean,
): boolean {
  return live && (runStatus === 'PENDING' || runStatus === 'RUNNING');
}

export function fromBackendLedgerEntry(e: BackendLedgerEntry): QuotaLedgerItem {
  return {
    id: e.id,
    createdAt: e.createdAt,
    changeType: e.changeType,
    deltaAvailable: e.deltaAvailable,
    deltaFrozen: e.deltaFrozen,
    balanceAfter: e.balanceAfter,
    description: e.description,
  };
}

export function fromBackendAnnouncement(a: BackendAnnouncement): AnnouncementItem {
  return {
    id: a.id,
    title: a.title,
    bodyMd: a.bodyMd,
    level: a.level,
    displayMode: a.displayMode,
    isPinned: a.isPinned,
    startsAt: a.startsAt,
    endsAt: a.endsAt,
  };
}

export function fromBackendSupportGroup(g: BackendSupportGroup): SupportGroupItem {
  return {
    id: g.id,
    name: g.name,
    tag: g.tag,
    description: g.description,
    joinStatus: g.joinStatus,
    qrPublicUrl: g.qrPublicUrl,
    sortOrder: g.sortOrder,
    updatedAt: g.updatedAt,
  };
}

export function fromBackendUpdateResponse(
  res: BackendTauriUpdateResponse | null,
  currentVersion: string,
): AppUpdateInfo {
  if (!res) {
    return {
      available: false,
      currentVersion,
      latestVersion: currentVersion,
      isForce: false,
    };
  }
  return {
    available: true,
    currentVersion,
    latestVersion: res.version,
    notes: res.notes,
    pubDate: res.pub_date,
    isForce: Boolean(res.isForce),
  };
}

/**
 * Runtime guard asserting zero prompt/rule leakage in sanitized DTO payloads.
 */
export function assertSanitizedPayload(payload: unknown): void {
  const serialized = JSON.stringify(payload);
  const leaked = findForbiddenTechnicalLeak(serialized);
  if (leaked) {
    throw new Error(`Security assertion failed: leaked forbidden term "${leaked}"`);
  }
}
