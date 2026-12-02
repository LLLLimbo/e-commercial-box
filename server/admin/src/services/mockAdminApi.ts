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
import { compareSemVer, parseSemVer } from '@/utils/semver';
import { AdminApiError } from './httpClient';

const NOW = Date.now();
const hoursAgo = (h: number): string => new Date(NOW - h * 3600_000).toISOString();
const daysAgo = (d: number): string => new Date(NOW - d * 86400_000).toISOString();
const daysLater = (d: number): string => new Date(NOW + d * 86400_000).toISOString();

function createMockStore() {
  let users: AppUser[] = [
    {
      id: 'u-001',
      phone: '13800138001',
      availableQuota: 120,
      frozenQuota: 5,
      totalGenerated: 84,
      status: 'active',
      createdAt: daysAgo(12),
      updatedAt: hoursAgo(1),
    },
    {
      id: 'u-002',
      phone: '13912345678',
      availableQuota: 0,
      frozenQuota: 0,
      totalGenerated: 30,
      status: 'active',
      createdAt: daysAgo(5),
      updatedAt: hoursAgo(6),
    },
    {
      id: 'u-003',
      phone: '13766668888',
      availableQuota: 14,
      frozenQuota: 0,
      totalGenerated: 16,
      status: 'disabled',
      createdAt: daysAgo(20),
      updatedAt: daysAgo(2),
    },
  ];

  let ledger: QuotaLedgerItem[] = [
    {
      id: 'led-001',
      userId: 'u-001',
      userPhone: '13800138001',
      idempotencyKey: 'redeem:code-001',
      changeType: 'redeem',
      deltaAvailable: 100,
      deltaFrozen: 0,
      balanceAfter: 125,
      frozenAfter: 0,
      refType: 'redemption_code',
      refId: 'rc-001',
      description: '兑换套餐【30元上新包】+100张',
      createdAt: hoursAgo(18),
    },
    {
      id: 'led-002',
      userId: 'u-001',
      userPhone: '13800138001',
      idempotencyKey: 'reserve:run-001',
      changeType: 'reserve',
      deltaAvailable: -5,
      deltaFrozen: 5,
      balanceAfter: 120,
      frozenAfter: 5,
      refType: 'generation_run',
      refId: 'run-001',
      description: '发起 Ozon 商品卡生成任务预占 5 张',
      createdAt: hoursAgo(1),
    },
  ];

  let packages: PackageItem[] = [
    {
      id: 'pkg-001',
      name: '10元基础体验包',
      displayPriceCents: 1000,
      quotaAmount: 30,
      status: 'active',
      sortOrder: 10,
      remark: '淘宝基础引流档，永久有效',
      createdAt: daysAgo(30),
      updatedAt: daysAgo(10),
    },
    {
      id: 'pkg-002',
      name: '30元上新热销包',
      displayPriceCents: 2990,
      quotaAmount: 100,
      status: 'active',
      sortOrder: 20,
      remark: '主力热销套餐，永久有效',
      createdAt: daysAgo(30),
      updatedAt: daysAgo(5),
    },
    {
      id: 'pkg-003',
      name: '99元团队大额包',
      displayPriceCents: 9900,
      quotaAmount: 400,
      status: 'inactive',
      sortOrder: 30,
      remark: '大卖家批量采购档',
      createdAt: daysAgo(25),
      updatedAt: daysAgo(1),
    },
  ];

  let batches: RedemptionBatch[] = [
    {
      id: 'bat-001',
      packageId: 'pkg-002',
      packageName: '30元上新热销包',
      batchName: '淘宝10月第一批',
      channelTag: 'taobao',
      totalCount: 50,
      redeemedCount: 12,
      codeExpiresAt: daysLater(90),
      status: 'active',
      createdBy: 'admin',
      createdAt: daysAgo(4),
    },
  ];

  let codes: RedemptionCodeItem[] = [
    {
      id: 'rc-001',
      batchId: 'bat-001',
      batchName: '淘宝10月第一批',
      packageId: 'pkg-002',
      packageName: '30元上新热销包',
      codeMask: 'OZ7A-****-****-K9M2',
      status: 'redeemed',
      redeemedBy: 'u-001',
      redeemedByPhone: '13800138001',
      redeemedAt: hoursAgo(18),
      redeemedDevice: 'win-desktop-01',
      createdAt: daysAgo(4),
    },
    {
      id: 'rc-002',
      batchId: 'bat-001',
      batchName: '淘宝10月第一批',
      packageId: 'pkg-002',
      packageName: '30元上新热销包',
      codeMask: 'XP4R-****-****-T8W3',
      status: 'unused',
      createdAt: daysAgo(4),
    },
  ];

  let runs: GenerationRunItem[] = [
    {
      id: 'run-001',
      projectId: 'proj-001',
      projectName: '保温杯不锈钢 500ml Ozon 主图',
      userId: 'u-001',
      userPhone: '13800138001',
      runType: 'create',
      status: 'RUNNING',
      stage: 'GENERATE',
      ruleVersion: 13,
      reservedQuota: 5,
      deductedQuota: 2,
      createdAt: hoursAgo(1),
      updatedAt: hoursAgo(0.2),
    },
    {
      id: 'run-002',
      projectId: 'proj-002',
      projectName: '便携化妆刷5件套',
      userId: 'u-002',
      userPhone: '13912345678',
      runType: 'create',
      status: 'INTERRUPTED',
      stage: 'ART_DIRECTION',
      ruleVersion: 13,
      reservedQuota: 5,
      deductedQuota: 0,
      errorCode: 'UPSTREAM_TIMEOUT',
      errorMessage: '上游生图网关读取超时，待租约巡检核实或人工触发 reconcile',
      createdAt: hoursAgo(5),
      updatedAt: hoursAgo(4),
    },
  ];

  let providers: AiProviderItem[] = [
    {
      id: 'prov-llm-1',
      name: '主力 GPT-6-Luna',
      poolType: 'llm_vision',
      protocol: 'openai_responses',
      baseUrl: 'https://api.example-llm.internal/v1',
      apiKeyMasked: 'sk-****8a91',
      modelId: 'gpt-6-luna',
      extraConfig: { structuredOutputMode: 'json_schema' },
      priority: 1,
      weight: 100,
      maxConcurrency: 20,
      enabled: true,
      circuitState: 'CLOSED',
      p95LatencyMs: 1420,
      successRate: 99.4,
      createdAt: daysAgo(20),
      updatedAt: hoursAgo(2),
    },
    {
      id: 'prov-llm-2',
      name: '备用 Gemini Vision',
      poolType: 'llm_vision',
      protocol: 'gemini_native',
      baseUrl: 'https://generativelanguage.googleapis.com',
      apiKeyMasked: 'AIza****7x20',
      modelId: 'gemini-2.5-pro',
      extraConfig: {},
      priority: 2,
      weight: 60,
      maxConcurrency: 10,
      enabled: true,
      circuitState: 'HALF_OPEN',
      p95LatencyMs: 2150,
      successRate: 95.1,
      createdAt: daysAgo(20),
      updatedAt: hoursAgo(1),
    },
    {
      id: 'prov-img-1',
      name: '主力 GPT-Image-2.5-Flare',
      poolType: 'image_gen',
      protocol: 'openai_images',
      baseUrl: 'https://api.example-img.internal/v1',
      apiKeyMasked: 'sk-****3d44',
      modelId: 'gpt-image-2.5-flare',
      extraConfig: { aspectRatio: '3:4', size: '1152x1536' },
      priority: 1,
      weight: 100,
      maxConcurrency: 16,
      enabled: true,
      circuitState: 'CLOSED',
      p95LatencyMs: 4800,
      successRate: 98.6,
      createdAt: daysAgo(20),
      updatedAt: hoursAgo(2),
    },
    {
      id: 'prov-img-2',
      name: '备选 Evolink 异步通道',
      poolType: 'image_gen',
      protocol: 'evolink_tasks',
      baseUrl: 'https://api.evolink.internal/v1',
      apiKeyMasked: 'ev-****1c09',
      modelId: 'evolink-ozon-3x4',
      extraConfig: { pollIntervalMs: 1500 },
      priority: 2,
      weight: 50,
      maxConcurrency: 8,
      enabled: true,
      circuitState: 'OPEN',
      circuitOpenUntil: daysLater(0.01),
      p95LatencyMs: 8900,
      successRate: 78.2,
      createdAt: daysAgo(15),
      updatedAt: hoursAgo(0.3),
    },
  ];

  let prompts: PromptTemplateItem[] = [
    {
      key: 'grounding',
      label: 'Grounding 事实锚定规则',
      content: '仅使用经过参考图与商品资料核验的事实，严禁编造参数、件数与认证标识。',
      defaultContent: '仅使用经过参考图与商品资料核验的事实，严禁编造参数、件数与认证标识。',
      version: 13,
      updatedBy: 'admin',
      updatedAt: daysAgo(10),
    },
    {
      key: 'analysis',
      label: 'Analysis 商品识别分析',
      content: '提取商品主体轮廓、可见部件结构、印字与材质线索，绑定 sourceId 事实表。',
      defaultContent: '提取商品主体轮廓、可见部件结构、印字与材质线索，绑定 sourceId 事实表。',
      version: 13,
      updatedBy: 'admin',
      updatedAt: daysAgo(10),
    },
    {
      key: 'planning',
      label: 'Planning Ozon 内容规划',
      content: '围绕 Ozon 俄语买家核心购买疑问规划主图与详情图结构，售卖数量严格遵循优先级。',
      defaultContent: '围绕 Ozon 俄语买家核心购买疑问规划主图与详情图结构，售卖数量严格遵循优先级。',
      version: 13,
      updatedBy: 'admin',
      updatedAt: daysAgo(10),
    },
    {
      key: 'direction',
      label: 'Direction 视觉分镜指令',
      content: '规划 3:4 竖版摄影与信息图取景边界、俄语 textBlocks 文案与像素裁切窗口。',
      defaultContent: '规划 3:4 竖版摄影与信息图取景边界、俄语 textBlocks 文案与像素裁切窗口。',
      version: 13,
      updatedBy: 'admin',
      updatedAt: daysAgo(10),
    },
    {
      key: 'image',
      label: 'Image 生图执行模板',
      content: '严格保持商品身份锚点一致，生成高质感 3:4 商业图，禁止虚构赠品或错误俄语拼写。',
      defaultContent: '严格保持商品身份锚点一致，生成高质感 3:4 商业图，禁止虚构赠品或错误俄语拼写。',
      version: 13,
      updatedBy: 'admin',
      updatedAt: daysAgo(10),
    },
    {
      key: 'review',
      label: 'Review 合规校对规则',
      content: '校对俄语售卖数量、成员绑定与禁止出现的水印/虚假标签。',
      defaultContent: '校对俄语售卖数量、成员绑定与禁止出现的水印/虚假标签。',
      version: 13,
      updatedBy: 'admin',
      updatedAt: daysAgo(10),
    },
    {
      key: 'composition',
      label: 'Composition 套装组合规则',
      content: '首张主图必须展示完整套装（complete），逐一核对成员数量、标签与参考图 memberIds 映射。',
      defaultContent: '首张主图必须展示完整套装（complete），逐一核对成员数量、标签与参考图 memberIds 映射。',
      version: 13,
      updatedBy: 'admin',
      updatedAt: daysAgo(10),
    },
  ];

  let announcements: AnnouncementItem[] = [
    {
      id: 'ann-001',
      title: '熊掌柜 Ozon 工具箱 v1.0 正式上线通知',
      bodyMd: '支持单商品俄语 3:4 详情图一键直出、7天云端自动清理与本地高速缓存。',
      level: 'info',
      displayMode: 'banner',
      isPinned: true,
      startsAt: daysAgo(3),
      endsAt: daysLater(30),
      status: 'published',
      createdAt: daysAgo(3),
    },
  ];

  let releases: AppReleaseItem[] = [
    {
      id: 'rel-001',
      platform: 'windows-x86_64',
      version: '1.0.0',
      minRequiredVersion: '1.0.0',
      isForce: false,
      releaseNotes: '首个正式商业化版本，支持 Windows x64 自动更新与本地缓存。',
      ossObjectKey: 'assets/releases/windows-x86_64/1.0.0/ozon-toolbox_1.0.0_x64-setup.nsis.zip',
      downloadUrl: 'https://oss.example.com/assets/releases/windows-x86_64/1.0.0/ozon-toolbox_1.0.0_x64-setup.nsis.zip',
      ed25519Signature: 'dW50cnVzdGVkIGNvbW1lbnQ6IG1pbmlzaWduIHB1YmxpYyBrZXk...',
      status: 'published',
      publishedAt: daysAgo(5),
    },
    {
      id: 'rel-002',
      platform: 'macos-aarch64',
      version: '1.0.0',
      minRequiredVersion: '1.0.0',
      isForce: false,
      releaseNotes: 'Apple Silicon (M1-M4) 原生构建包。',
      ossObjectKey: 'assets/releases/macos-aarch64/1.0.0/ozon-toolbox_1.0.0_aarch64.app.tar.gz',
      downloadUrl: 'https://oss.example.com/assets/releases/macos-aarch64/1.0.0/ozon-toolbox_1.0.0_aarch64.app.tar.gz',
      ed25519Signature: 'dW50cnVzdGVkIGNvbW1lbnQ6IG1hY29zIGFhcmNoNjQgc2ln...',
      status: 'published',
      publishedAt: daysAgo(5),
    },
    {
      id: 'rel-003',
      platform: 'macos-x86_64',
      version: '1.0.1',
      minRequiredVersion: '1.0.0',
      isForce: false,
      releaseNotes: 'Intel Mac 候选草稿版本，待补全签名后发布。',
      ossObjectKey: 'assets/releases/macos-x86_64/1.0.1/ozon-toolbox_1.0.1_x64.app.tar.gz',
      downloadUrl: 'oss://assets/releases/macos-x86_64/1.0.1/ozon-toolbox_1.0.1_x64.app.tar.gz',
      ed25519Signature: '',
      status: 'draft',
      publishedAt: daysAgo(1),
    },
  ];

  let supportGroups: SupportGroupItem[] = [
    {
      id: 'sg-001',
      name: 'Ozon 卖家交流 1 群',
      tag: '官方售后',
      description: '兑换码核销、软件使用指导与问题反馈',
      joinStatus: 'open',
      qrObjectKey: 'assets/wechat-groups/sg-001/placeholder.png',
      qrPublicUrl: 'data:image/svg+xml;utf8,<svg xmlns="http://www.w3.org/2000/svg" width="200" height="200"><rect width="200" height="200" fill="%23f0f4f9"/><rect x="24" y="24" width="152" height="152" fill="%23ffffff" stroke="%230b57d0" stroke-width="4"/><text x="100" y="96" text-anchor="middle" font-size="14" fill="%231f1f1f">Ozon 售后群</text><text x="100" y="118" text-anchor="middle" font-size="12" fill="%23444746">占位二维码</text></svg>',
      sortOrder: 10,
      enabled: true,
      updatedAt: daysAgo(2),
    },
  ];

  let auditLogs: AuditLogItem[] = [
    {
      id: 'aud-001',
      adminId: 'adm-001',
      adminUsername: 'admin',
      action: 'BATCH_CREATE',
      targetType: 'redemption_batch',
      targetId: 'bat-001',
      detail: { batchName: '淘宝10月第一批', totalCount: 50, packageName: '30元上新热销包' },
      createdAt: daysAgo(4),
    },
  ];

  const addAudit = (action: string, targetType: string, targetId: string, detail: Record<string, unknown>) => {
    auditLogs = [
      {
        id: `aud-${Date.now()}-${Math.floor(Math.random() * 1000)}`,
        adminId: 'adm-001',
        adminUsername: 'admin',
        action,
        targetType,
        targetId,
        detail,
        createdAt: new Date().toISOString(),
      },
      ...auditLogs,
    ];
  };

  const paginate = <T,>(list: T[], query: PageQuery = {}): PageResult<T> => {
    const page = Math.max(1, query.page ?? 1);
    const pageSize = Math.max(1, query.pageSize ?? 10);
    const start = (page - 1) * pageSize;
    return {
      items: list.slice(start, start + pageSize),
      total: list.length,
      page,
      pageSize,
    };
  };

  return {
    async login(payload: LoginRequest): Promise<LoginResponse> {
      if (!payload.username || !payload.password) {
        throw new AdminApiError(400, 'INVALID_PARAMS', '请输入管理员账号与密码');
      }
      if (payload.password === 'wrong') {
        throw new AdminApiError(401, 'INVALID_CREDENTIALS', '账号或密码错误');
      }
      return {
        accessToken: `mock-admin-jwt-${Date.now()}`,
        admin: {
          id: 'adm-001',
          username: payload.username,
          role: 'super_admin',
        },
      };
    },

    async getDashboardStats(): Promise<DashboardStats> {
      return {
        todayNewUsers: 18,
        todayRedeemedQuota: 640,
        todaySuccessImages: 412,
        todayFailedImages: 9,
        activeRuns: runs.filter((r) => r.status === 'RUNNING' || r.status === 'PENDING').length,
        ossEphemeralCount: 1842,
        ossEphemeralBytes: 1_240_500_000,
        ossLongTermCount: releases.length + supportGroups.length,
        providerHealth: providers.map((p) => ({
          id: p.id,
          name: p.name,
          poolType: p.poolType,
          protocol: p.protocol,
          circuitState: p.circuitState,
          enabled: p.enabled,
          p95LatencyMs: p.p95LatencyMs ?? 1200,
          successRate: p.successRate ?? 99,
        })),
        trend7d: [
          { date: '11-26', newUsers: 9, redeemedQuota: 320, successImages: 210, failedImages: 4 },
          { date: '11-27', newUsers: 12, redeemedQuota: 450, successImages: 280, failedImages: 6 },
          { date: '11-28', newUsers: 15, redeemedQuota: 510, successImages: 315, failedImages: 5 },
          { date: '11-29', newUsers: 11, redeemedQuota: 390, successImages: 290, failedImages: 3 },
          { date: '11-30', newUsers: 16, redeemedQuota: 580, successImages: 365, failedImages: 7 },
          { date: '12-01', newUsers: 14, redeemedQuota: 610, successImages: 398, failedImages: 8 },
          { date: '12-02', newUsers: 18, redeemedQuota: 640, successImages: 412, failedImages: 9 },
        ],
      };
    },

    async listUsers(query: UserQuery = {}): Promise<PageResult<AppUser>> {
      const filtered = users.filter((u) => {
        if (query.phone && !u.phone.includes(query.phone.trim())) return false;
        if (query.status && u.status !== query.status) return false;
        return true;
      });
      return paginate(filtered, query);
    },

    async updateUserStatus(id: string, status: UserStatus): Promise<AppUser> {
      const target = users.find((u) => u.id === id);
      if (!target) throw new AdminApiError(404, 'NOT_FOUND', '用户不存在');
      target.status = status;
      target.updatedAt = new Date().toISOString();
      addAudit('USER_STATUS_CHANGE', 'user', id, { phone: target.phone, status });
      return { ...target };
    },

    async adjustUserQuota(id: string, payload: QuotaAdjustPayload): Promise<AppUser> {
      if (!payload.reason || !payload.reason.trim()) {
        throw new AdminApiError(400, 'REASON_REQUIRED', '人工调账必须填写原因');
      }
      const target = users.find((u) => u.id === id);
      if (!target) throw new AdminApiError(404, 'NOT_FOUND', '用户不存在');
      const nextAvail = target.availableQuota + payload.deltaAvailable;
      if (nextAvail < 0) {
        throw new AdminApiError(400, 'QUOTA_NEGATIVE', '扣减后可用额度不能小于 0');
      }
      target.availableQuota = nextAvail;
      target.updatedAt = new Date().toISOString();
      ledger = [
        {
          id: `led-${Date.now()}`,
          userId: target.id,
          userPhone: target.phone,
          idempotencyKey: `admin_adjust:${target.id}:${Date.now()}`,
          changeType: 'admin_adjust',
          deltaAvailable: payload.deltaAvailable,
          deltaFrozen: 0,
          balanceAfter: nextAvail,
          frozenAfter: target.frozenQuota,
          refType: 'admin',
          refId: 'adm-001',
          description: `管理员人工调账: ${payload.reason.trim()}`,
          createdAt: new Date().toISOString(),
        },
        ...ledger,
      ];
      addAudit('QUOTA_ADJUST', 'user', id, {
        phone: target.phone,
        deltaAvailable: payload.deltaAvailable,
        balanceAfter: nextAvail,
        reason: payload.reason.trim(),
      });
      return { ...target };
    },

    async listQuotaLedger(query: QuotaLedgerQuery = {}): Promise<PageResult<QuotaLedgerItem>> {
      const filtered = ledger.filter((item) => {
        if (query.userId && item.userId !== query.userId) return false;
        if (query.phone && !(item.userPhone || '').includes(query.phone.trim())) return false;
        if (query.changeType && item.changeType !== query.changeType) return false;
        return true;
      });
      return paginate(filtered, query);
    },

    async listPackages(): Promise<PackageItem[]> {
      return [...packages].sort((a, b) => a.sortOrder - b.sortOrder);
    },

    async createPackage(payload: PackageSavePayload): Promise<PackageItem> {
      const created: PackageItem = {
        id: `pkg-${Date.now()}`,
        ...payload,
        createdAt: new Date().toISOString(),
        updatedAt: new Date().toISOString(),
      };
      packages = [...packages, created];
      addAudit('PACKAGE_CREATE', 'package', created.id, { ...payload });
      return created;
    },

    async updatePackage(id: string, payload: PackageSavePayload): Promise<PackageItem> {
      const idx = packages.findIndex((p) => p.id === id);
      if (idx === -1) throw new AdminApiError(404, 'NOT_FOUND', '套餐不存在');
      const updated = { ...packages[idx], ...payload, updatedAt: new Date().toISOString() };
      packages[idx] = updated;
      addAudit('PACKAGE_UPDATE', 'package', id, { ...payload });
      return updated;
    },

    async deletePackage(id: string): Promise<void> {
      packages = packages.filter((p) => p.id !== id);
      addAudit('PACKAGE_DELETE', 'package', id, {});
    },

    async listRedemptionBatches(query: PageQuery = {}): Promise<PageResult<RedemptionBatch>> {
      return paginate(batches, query);
    },

    async createRedemptionBatch(payload: CreateBatchPayload): Promise<RedemptionBatch> {
      if (payload.count < 1 || payload.count > 5000) {
        throw new AdminApiError(400, 'INVALID_COUNT', '单批生成数量必须在 1 至 5000 之间');
      }
      const pkg = packages.find((p) => p.id === payload.packageId);
      const batchId = `bat-${Date.now()}`;
      const batch: RedemptionBatch = {
        id: batchId,
        packageId: payload.packageId,
        packageName: pkg?.name ?? '未知套餐',
        batchName: payload.batchName,
        channelTag: payload.channelTag || 'taobao',
        totalCount: payload.count,
        redeemedCount: 0,
        codeExpiresAt: payload.codeExpiresAt ?? null,
        status: 'active',
        createdBy: 'admin',
        createdAt: new Date().toISOString(),
      };
      batches = [batch, ...batches];
      const sampleCount = Math.min(payload.count, 5);
      for (let i = 0; i < sampleCount; i += 1) {
        codes = [
          {
            id: `rc-${Date.now()}-${i}`,
            batchId,
            batchName: batch.batchName,
            packageId: batch.packageId,
            packageName: batch.packageName,
            codeMask: `M${i}A9-****-****-Z${i}K8`,
            status: 'unused',
            createdAt: batch.createdAt,
          },
          ...codes,
        ];
      }
      addAudit('BATCH_CREATE', 'redemption_batch', batchId, { ...payload });
      return batch;
    },

    async exportRedemptionBatchCsv(id: string): Promise<{ blob: Blob; filename: string }> {
      const batch = batches.find((b) => b.id === id);
      const lines = [
        'batch_name,package_name,code_plaintext,expires_at',
        `${batch?.batchName ?? id},${batch?.packageName ?? ''},ABCD-EFGH-JKLM-NPQR,${batch?.codeExpiresAt ?? ''}`,
        `${batch?.batchName ?? id},${batch?.packageName ?? ''},STUV-WXYZ-2345-6789,${batch?.codeExpiresAt ?? ''}`,
      ];
      return {
        blob: new Blob(['\uFEFF' + lines.join('\n')], { type: 'text/csv;charset=utf-8;' }),
        filename: `redemption-batch-${id}.csv`,
      };
    },

    async voidRedemptionBatch(id: string): Promise<void> {
      const batch = batches.find((b) => b.id === id);
      if (!batch) throw new AdminApiError(404, 'NOT_FOUND', '批次不存在');
      batch.status = 'voided';
      codes = codes.map((c) => (c.batchId === id && c.status === 'unused' ? { ...c, status: 'voided' } : c));
      addAudit('BATCH_VOID', 'redemption_batch', id, { batchName: batch.batchName });
    },

    async listRedemptionCodes(query: RedemptionCodeQuery = {}): Promise<PageResult<RedemptionCodeItem>> {
      const filtered = codes.filter((c) => {
        if (query.batchId && c.batchId !== query.batchId) return false;
        if (query.status && c.status !== query.status) return false;
        if (query.codeMask && !c.codeMask.toLowerCase().includes(query.codeMask.trim().toLowerCase())) return false;
        if (query.redeemedPhone && !(c.redeemedByPhone || '').includes(query.redeemedPhone.trim())) return false;
        return true;
      });
      return paginate(filtered, query);
    },

    async voidRedemptionCode(id: string): Promise<void> {
      const target = codes.find((c) => c.id === id);
      if (!target) throw new AdminApiError(404, 'NOT_FOUND', '兑换码不存在');
      if (target.status === 'redeemed') {
        throw new AdminApiError(400, 'ALREADY_REDEEMED', '已核销兑换码不可作废');
      }
      target.status = 'voided';
      addAudit('CODE_VOID', 'redemption_code', id, { codeMask: target.codeMask });
    },

    async listRuns(query: RunQuery = {}): Promise<PageResult<GenerationRunItem>> {
      const filtered = runs.filter((r) => {
        if (query.status && r.status !== query.status) return false;
        if (query.runType && r.runType !== query.runType) return false;
        if (query.phone && !(r.userPhone || '').includes(query.phone.trim())) return false;
        if (query.projectId && !r.projectId.includes(query.projectId.trim())) return false;
        return true;
      });
      return paginate(filtered, query);
    },

    async reconcileRun(id: string): Promise<GenerationRunItem> {
      const target = runs.find((r) => r.id === id);
      if (!target) throw new AdminApiError(404, 'NOT_FOUND', '任务不存在');
      const unreleased = Math.max(0, target.reservedQuota - target.deductedQuota);
      target.status = target.deductedQuota > 0 ? 'PARTIAL' : 'FAILED';
      target.errorCode = target.errorCode || 'RECONCILED_BY_ADMIN';
      target.errorMessage = `管理员已人工对账并释放未落盘冻结额度 ${unreleased} 张`;
      target.updatedAt = new Date().toISOString();
      addAudit('RUN_RECONCILE', 'generation_run', id, { releasedQuota: unreleased });
      return { ...target };
    },

    async listProviders(poolType?: PoolType): Promise<AiProviderItem[]> {
      return providers
        .filter((p) => (!poolType ? true : p.poolType === poolType))
        .sort((a, b) => a.priority - b.priority);
    },

    async createProvider(payload: AiProviderSavePayload): Promise<AiProviderItem> {
      const item: AiProviderItem = {
        id: `prov-${Date.now()}`,
        name: payload.name,
        poolType: payload.poolType,
        protocol: payload.protocol,
        baseUrl: payload.baseUrl,
        apiKeyMasked: payload.apiKey ? `${payload.apiKey.slice(0, 3)}****${payload.apiKey.slice(-4)}` : 'sk-****mock',
        modelId: payload.modelId,
        extraConfig: payload.extraConfig || {},
        priority: payload.priority,
        weight: payload.weight,
        maxConcurrency: payload.maxConcurrency,
        enabled: payload.enabled,
        circuitState: 'CLOSED',
        p95LatencyMs: 0,
        successRate: 100,
        createdAt: new Date().toISOString(),
        updatedAt: new Date().toISOString(),
      };
      providers = [...providers, item];
      addAudit('PROVIDER_CREATE', 'ai_provider', item.id, { name: item.name, poolType: item.poolType });
      return item;
    },

    async updateProvider(id: string, payload: Partial<AiProviderSavePayload>): Promise<AiProviderItem> {
      const idx = providers.findIndex((p) => p.id === id);
      if (idx === -1) throw new AdminApiError(404, 'NOT_FOUND', '供应商不存在');
      const current = providers[idx];
      const updated: AiProviderItem = {
        ...current,
        ...payload,
        apiKeyMasked: payload.apiKey
          ? `${payload.apiKey.slice(0, 3)}****${payload.apiKey.slice(-4)}`
          : current.apiKeyMasked,
        updatedAt: new Date().toISOString(),
      };
      providers[idx] = updated;
      addAudit('PROVIDER_UPDATE', 'ai_provider', id, { name: updated.name, enabled: updated.enabled, priority: updated.priority });
      return updated;
    },

    async deleteProvider(id: string): Promise<void> {
      providers = providers.filter((p) => p.id !== id);
      addAudit('PROVIDER_DELETE', 'ai_provider', id, {});
    },

    async resetProviderCircuit(id: string): Promise<AiProviderItem> {
      const target = providers.find((p) => p.id === id);
      if (!target) throw new AdminApiError(404, 'NOT_FOUND', '供应商不存在');
      target.circuitState = 'CLOSED';
      target.circuitOpenUntil = null;
      target.updatedAt = new Date().toISOString();
      addAudit('PROVIDER_CIRCUIT_RESET', 'ai_provider', id, { name: target.name });
      return { ...target };
    },

    async listPrompts(): Promise<PromptTemplateItem[]> {
      return [...prompts];
    },

    async updatePrompt(key: PromptKey, content: string): Promise<PromptTemplateItem> {
      const target = prompts.find((p) => p.key === key);
      if (!target) throw new AdminApiError(404, 'NOT_FOUND', '模板不存在');
      target.content = content;
      target.version += 1;
      target.updatedBy = 'admin';
      target.updatedAt = new Date().toISOString();
      addAudit('PROMPT_UPDATE', 'prompt_template', key, { version: target.version });
      return { ...target };
    },

    async resetPrompt(key: PromptKey): Promise<PromptTemplateItem> {
      const target = prompts.find((p) => p.key === key);
      if (!target) throw new AdminApiError(404, 'NOT_FOUND', '模板不存在');
      target.content = target.defaultContent;
      target.version += 1;
      target.updatedBy = 'admin';
      target.updatedAt = new Date().toISOString();
      addAudit('PROMPT_RESET', 'prompt_template', key, { version: target.version });
      return { ...target };
    },

    async previewPrompt(payload: PromptPreviewRequest): Promise<PromptPreviewResponse> {
      const baseTitle = payload.sampleTitle || (payload.mode === 'composition' ? '彩妆刷 5 件组合套装' : '不锈钢真空保温杯 500ml');
      const baseSpecs = payload.sampleSpecs || '材质: 304不锈钢; 语言: ru-RU; 画幅: 3:4';
      const activeKey = payload.key || (payload.mode === 'composition' ? 'composition' : 'direction');
      const tpl = prompts.find((p) => p.key === activeKey);
      const effectiveContent = payload.contentOverride ?? tpl?.content ?? '';
      const compositionRule = prompts.find((p) => p.key === 'composition')?.content ?? '';

      const sections = [
        { title: `当前模板 (${activeKey})`, content: effectiveContent },
        { title: '示例商品资料', content: `标题: ${baseTitle}\n规格: ${baseSpecs}` },
      ];
      if (payload.mode === 'composition') {
        sections.push({
          title: '套装成员规则拼装',
          content: `${compositionRule}\n成员示例: ${payload.sampleMembers || '粉底刷 x1, 散粉刷 x1, 眼影刷 x3'}`,
        });
      }

      return {
        assembledPrompt: sections.map((s) => `### ${s.title}\n${s.content}`).join('\n\n'),
        sections,
        warnings: [],
      };
    },

    async listAnnouncements(query: PageQuery = {}): Promise<PageResult<AnnouncementItem>> {
      return paginate(announcements, query);
    },

    async createAnnouncement(payload: AnnouncementSavePayload): Promise<AnnouncementItem> {
      const item: AnnouncementItem = {
        id: `ann-${Date.now()}`,
        ...payload,
        createdAt: new Date().toISOString(),
      };
      announcements = [item, ...announcements];
      addAudit('ANNOUNCEMENT_CREATE', 'announcement', item.id, { title: item.title });
      return item;
    },

    async updateAnnouncement(id: string, payload: AnnouncementSavePayload): Promise<AnnouncementItem> {
      const idx = announcements.findIndex((a) => a.id === id);
      if (idx === -1) throw new AdminApiError(404, 'NOT_FOUND', '公告不存在');
      announcements[idx] = { ...announcements[idx], ...payload };
      addAudit('ANNOUNCEMENT_UPDATE', 'announcement', id, { title: payload.title, status: payload.status });
      return announcements[idx];
    },

    async deleteAnnouncement(id: string): Promise<void> {
      announcements = announcements.filter((a) => a.id !== id);
      addAudit('ANNOUNCEMENT_DELETE', 'announcement', id, {});
    },

    async listReleases(platform?: ReleasePlatform): Promise<AppReleaseItem[]> {
      return releases.filter((r) => (!platform ? true : r.platform === platform));
    },

    async createRelease(payload: AppReleaseSavePayload): Promise<AppReleaseItem> {
      if (payload.status === 'published' && !payload.ed25519Signature.trim()) {
        throw new AdminApiError(400, 'SIGNATURE_REQUIRED', '发布状态必须填写 Ed25519 签名');
      }
      const item: AppReleaseItem = {
        id: `rel-${Date.now()}`,
        ...payload,
        publishedAt: new Date().toISOString(),
      };
      releases = [item, ...releases];
      addAudit('RELEASE_CREATE', 'app_release', item.id, { platform: item.platform, version: item.version });
      return item;
    },

    async updateRelease(id: string, payload: Partial<AppReleaseSavePayload>): Promise<AppReleaseItem> {
      const idx = releases.findIndex((r) => r.id === id);
      if (idx === -1) throw new AdminApiError(404, 'NOT_FOUND', '版本不存在');
      const merged: AppReleaseItem = { ...releases[idx], ...payload };
      if (merged.status === 'published' && !merged.ed25519Signature.trim()) {
        throw new AdminApiError(400, 'SIGNATURE_REQUIRED', '发布状态必须填写 Ed25519 签名');
      }
      releases[idx] = merged;
      addAudit('RELEASE_UPDATE', 'app_release', id, {
        platform: merged.platform,
        version: merged.version,
        status: merged.status,
      });
      return merged;
    },

    async deleteRelease(id: string): Promise<void> {
      releases = releases.filter((r) => r.id !== id);
      addAudit('RELEASE_DELETE', 'app_release', id, {});
    },

    async presignReleaseUpload(payload: ReleaseUploadPresignRequest): Promise<ReleaseUploadPresignResult> {
      if (!parseSemVer(payload.version)) {
        throw new AdminApiError(400, 'INVALID_SEMVER', '版本号必须符合 SemVer 格式');
      }
      const objectKey = `assets/releases/${payload.platform}/${payload.version.trim()}/${payload.filename.trim()}`;
      return {
        objectKey,
        uploadUrl: `https://mock-oss.example.com/${objectKey}?presign=put`,
        headers: { 'Content-Type': payload.contentType || 'application/octet-stream' },
        downloadUrl: `oss://${objectKey}`,
        expiresAt: new Date(Date.now() + 15 * 60_000).toISOString(),
      };
    },

    async uploadReleaseArtifact(
      platform: ReleasePlatform,
      version: string,
      file: File,
    ): Promise<ReleaseUploadResult> {
      if (!parseSemVer(version)) {
        throw new AdminApiError(400, 'INVALID_SEMVER', '请先填写合法 SemVer 版本号（如 1.0.1）');
      }
      const allowedExts = ['.exe', '.msi', '.dmg', '.zip', '.tar.gz', '.tgz', '.appimage', '.sig'];
      const lower = file.name.toLowerCase();
      if (!allowedExts.some((ext) => lower.endsWith(ext))) {
        throw new AdminApiError(400, 'UNSUPPORTED_FILE', '仅支持 .exe/.msi/.dmg/.zip/.tar.gz/.tgz/.AppImage 安装包');
      }
      const objectKey = `assets/releases/${platform}/${version.trim()}/${file.name}`;
      addAudit('RELEASE_UPLOAD', 'storage', objectKey, { fileSize: file.size });
      return {
        objectKey,
        downloadUrl: `oss://${objectKey}`,
        filename: file.name,
        fileSize: file.size || 1024,
        sha256: 'e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855',
        etag: `"mock-etag-${Date.now()}"`,
      };
    },

    async getReleaseDownloadUrl(id: string): Promise<ReleaseDownloadInfo> {
      const target = releases.find((r) => r.id === id);
      if (!target) throw new AdminApiError(404, 'NOT_FOUND', '版本不存在');
      const resolvedUrl = target.downloadUrl.startsWith('oss://')
        ? `https://mock-oss.example.com/${target.ossObjectKey}?presign=get`
        : target.downloadUrl;
      return {
        exists: Boolean(target.ossObjectKey),
        objectKey: target.ossObjectKey,
        downloadUrl: resolvedUrl,
        fileSize: 48_234_496,
        etag: '"mock-etag-verified"',
        contentType: 'application/octet-stream',
      };
    },

    async previewReleaseCheck(payload: ReleaseCheckPreviewRequest): Promise<ReleaseCheckPreviewResponse> {
      if (!parseSemVer(payload.currentVersion)) {
        throw new AdminApiError(400, 'INVALID_SEMVER', '模拟当前版本号必须为 SemVer（如 1.0.0）');
      }
      const published = releases
        .filter((r) => r.platform === payload.platform && r.status === 'published')
        .sort((a, b) => compareSemVer(b.version, a.version));
      const latest = published[0];
      if (!latest || compareSemVer(payload.currentVersion, latest.version) >= 0) {
        return { hasUpdate: false, update: null };
      }
      const isForce =
        latest.isForce || compareSemVer(payload.currentVersion, latest.minRequiredVersion) < 0;
      const url = latest.downloadUrl.startsWith('oss://')
        ? `https://mock-oss.example.com/${latest.ossObjectKey}?presign=get`
        : latest.downloadUrl;
      return {
        hasUpdate: true,
        update: {
          version: latest.version,
          notes: latest.releaseNotes,
          pub_date: latest.publishedAt,
          url,
          signature: latest.ed25519Signature,
          isForce,
          minRequiredVersion: latest.minRequiredVersion,
        },
      };
    },

    async listSupportGroups(): Promise<SupportGroupItem[]> {
      return [...supportGroups].sort((a, b) => a.sortOrder - b.sortOrder);
    },

    async createSupportGroup(payload: SupportGroupSavePayload): Promise<SupportGroupItem> {
      const item: SupportGroupItem = {
        id: `sg-${Date.now()}`,
        ...payload,
        updatedAt: new Date().toISOString(),
      };
      supportGroups = [...supportGroups, item];
      addAudit('SUPPORT_GROUP_CREATE', 'support_group', item.id, { name: item.name });
      return item;
    },

    async updateSupportGroup(id: string, payload: SupportGroupSavePayload): Promise<SupportGroupItem> {
      const idx = supportGroups.findIndex((g) => g.id === id);
      if (idx === -1) throw new AdminApiError(404, 'NOT_FOUND', '微信群配置不存在');
      supportGroups[idx] = { ...supportGroups[idx], ...payload, updatedAt: new Date().toISOString() };
      addAudit('SUPPORT_GROUP_UPDATE', 'support_group', id, { name: payload.name, joinStatus: payload.joinStatus });
      return supportGroups[idx];
    },

    async deleteSupportGroup(id: string): Promise<void> {
      supportGroups = supportGroups.filter((g) => g.id !== id);
      addAudit('SUPPORT_GROUP_DELETE', 'support_group', id, {});
    },

    async uploadSupportGroupQr(file: File): Promise<UploadQrResult> {
      const objectKey = `assets/wechat-groups/upload/${Date.now()}-${file.name}`;
      const publicUrl =
        typeof URL !== 'undefined' && typeof URL.createObjectURL === 'function'
          ? URL.createObjectURL(file)
          : `https://oss.example.com/${objectKey}`;
      return { objectKey, publicUrl };
    },

    async listAuditLogs(query: AuditLogQuery = {}): Promise<PageResult<AuditLogItem>> {
      const filtered = auditLogs.filter((log) => {
        if (query.adminUsername && !(log.adminUsername || '').includes(query.adminUsername.trim())) return false;
        if (query.action && !log.action.includes(query.action.trim())) return false;
        if (query.targetType && log.targetType !== query.targetType) return false;
        return true;
      });
      return paginate(filtered, query);
    },
  };
}

export type MockAdminStore = ReturnType<typeof createMockStore>;
export const mockAdminStore = createMockStore();
