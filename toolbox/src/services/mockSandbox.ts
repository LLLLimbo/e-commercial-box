import type {
  AnnouncementItem,
  AppUpdateInfo,
  OzonAnalysisResult,
  OzonProduct,
  ProjectRecord,
  ProjectSection,
  QuotaLedgerItem,
  QuotaSummary,
  RedeemResult,
  SupportGroupItem,
  UserProfile,
} from '@/types/domain';
import { tauriBridge } from '@/services/tauriBridge';
import { formatRedemptionCode, isCompleteRedemptionCode, makeSvgDataUri, maskPhone } from '@/utils/format';

export interface SandboxState {
  user: UserProfile | null;
  quota: QuotaSummary;
  ledger: QuotaLedgerItem[];
  projects: ProjectRecord[];
  announcements: AnnouncementItem[];
  supportGroups: SupportGroupItem[];
  updateInfo: AppUpdateInfo;
  usedCodes: string[];
}

const SANDBOX_STORAGE_KEY = 'ozon_toolbox_sandbox_v1';

function buildInitialProjects(userId: string): ProjectRecord[] {
  const now = Date.now();
  const day = 24 * 3600 * 1000;
  const heroMainImg = makeSvgDataUri(
    'ТЕРМОС ИЗ СТАЛИ 500 МЛ',
    'Держит тепло 12 ч · Герметичная крышка',
    'ХИТ OZON',
    { bg1: '#EFF4FB', bg2: '#D8E6FB', accent: '#1A73E8' },
  );
  const heroAux1 = makeSvgDataUri(
    'НЕРЖАВЕЮЩАЯ СТАЛЬ 304',
    'Пищевой сплав без запаха и БФА',
    'КАЧЕСТВО',
    { bg1: '#F4F7FB', bg2: '#E3EAF7', accent: '#137333' },
  );
  const heroAux2 = makeSvgDataUri(
    'УДОБНО В ДОРОГЕ',
    'Открытие одной рукой · Подстаканник',
    'КОМФОРТ',
    { bg1: '#F7F3FB', bg2: '#EAE0F7', accent: '#7B4BB7' },
  );

  const safeSections: ProjectSection[] = [
    {
      id: 'sec-thermos-1',
      orderIndex: 0,
      kind: 'HERO',
      imageRole: 'catalog_main',
      title: '主图 · 核心卖点海报',
      objective: '展现不锈钢保温杯立体质感，突出 500ml 容量与 12 小时锁温',
      buyerQuestion: '这款保温杯容量多少、保温性能如何？',
      editableCopy: 'ТЕРМОС ИЗ СТАЛИ 500 МЛ\nДержит тепло до 12 часов\nГерметичный замок',
      userOverrideNote: '',
      referenceAssetIds: ['ref-1'],
      referenceFileNames: ['thermos-front.png'],
      saleQuantityNote: '1件（默认单品）',
      factsTags: ['500 мл', 'Сталь 304', 'Тепло 12 ч'],
      status: 'ready',
      currentAssetId: 'ast-thermos-1-v2',
      versions: [
        {
          assetId: 'ast-thermos-1-v1',
          versionNumber: 1,
          imageUrl: heroAux1,
          isCached: true,
          width: 900,
          height: 1200,
          ratioValid: true,
          createdAt: new Date(now - 2 * 3600 * 1000).toISOString(),
        },
        {
          assetId: 'ast-thermos-1-v2',
          versionNumber: 2,
          imageUrl: heroMainImg,
          isCached: true,
          width: 900,
          height: 1200,
          ratioValid: true,
          createdAt: new Date(now - 3600 * 1000).toISOString(),
        },
      ],
    },
    {
      id: 'sec-thermos-2',
      orderIndex: 1,
      kind: 'HERO',
      imageRole: 'catalog_aux',
      title: '附图 2 · 材质安全特写',
      objective: '特写 304 食品级不锈钢内胆与无双酚 A 安全说明',
      buyerQuestion: '内胆是什么材质，是否有异味？',
      editableCopy: 'ПИЩЕВАЯ СТАЛЬ 304\nБез запаха и BPA\nДвойные стенки',
      userOverrideNote: '',
      referenceAssetIds: ['ref-1'],
      referenceFileNames: ['thermos-front.png'],
      saleQuantityNote: '1件（默认单品）',
      factsTags: ['Сталь 304', 'Без BPA'],
      status: 'ready',
      currentAssetId: 'ast-thermos-2-v1',
      versions: [
        {
          assetId: 'ast-thermos-2-v1',
          versionNumber: 1,
          imageUrl: heroAux1,
          isCached: true,
          width: 900,
          height: 1200,
          ratioValid: true,
          createdAt: new Date(now - 3600 * 1000).toISOString(),
        },
      ],
    },
    {
      id: 'sec-thermos-3',
      orderIndex: 2,
      kind: 'HERO',
      imageRole: 'catalog_aux',
      title: '附图 3 · 车载单手开盖场景',
      objective: '展现单手按压弹盖动作与汽车杯架适配性',
      buyerQuestion: '开车或通勤时单手方便打开吗？',
      editableCopy: 'ОТКРЫТИЕ ОДНОЙ РУКОЙ\nПодходит в подстаканник\nНе протекает в сумке',
      userOverrideNote: '',
      referenceAssetIds: ['ref-1'],
      referenceFileNames: ['thermos-front.png'],
      saleQuantityNote: '1件（默认单品）',
      factsTags: ['Кнопка-фиксатор'],
      status: 'ready',
      currentAssetId: 'ast-thermos-3-v1',
      versions: [
        {
          assetId: 'ast-thermos-3-v1',
          versionNumber: 1,
          imageUrl: heroAux2,
          isCached: true,
          width: 900,
          height: 1200,
          ratioValid: true,
          createdAt: new Date(now - 3500 * 1000).toISOString(),
        },
      ],
    },
  ];

  const defaultProduct: OzonProduct = {
    title: '304不锈钢便携保温杯 500ml 车载弹盖随行杯',
    specifications: '容量: 500ml; 材质: 304不锈钢 + PP杯盖; 保温时长: 12小时; 重量: 290g',
    saleMode: 'regular',
    saleQuantity: '1件',
    multipackMember: { id: 'm-1', name: '保温杯', quantity: 2, unit: '个' },
    bundleMembers: [
      { id: 'b-1', name: '保温杯主体', quantity: 1, unit: '个' },
      { id: 'b-2', name: '便携杯套', quantity: 1, unit: '个' },
    ],
  };

  return [
    {
      id: 'proj-thermos-safe',
      userId,
      name: '不锈钢保温杯 500ml',
      ozonProduct: defaultProduct,
      references: [
        {
          id: 'ref-1',
          assetId: 'ref-1',
          fileName: 'thermos-front.png',
          mimeType: 'image/png',
          fileSize: 420_000,
          previewUrl: heroMainImg,
          role: 'same_product',
          memberIds: [],
          isMainAnchor: true,
        },
      ],
      userDirection: '浅色极简背景，突出防漏与保温卖点',
      heroCount: 3,
      detailCount: 0,
      advancedMode: false,
      analysis: {
        productName: '不锈钢便携保温杯 500ml',
        category: '水杯茶具 / 保温杯',
        visibleStructureSummary: '磨砂圆柱杯身，顶部按压式弹盖带安全锁扣',
        uncertainties: ['侧面刻度不够清晰，不建议特写'],
        facts: [
          { sourceId: 'spec', label: '容量', value: '500 мл' },
          { sourceId: 'spec', label: '材质', value: 'Нержавеющая сталь 304' },
          { sourceId: 'spec', label: '保温', value: '12 часов' },
        ],
        suggestedRoles: [{ refId: 'ref-1', role: 'same_product' }],
        reanalyzeCount: 0,
        maxReanalyze: 3,
      },
      runStatus: 'COMPLETED',
      sections: safeSections,
      coverImageUrl: heroMainImg,
      isCachedLocally: true,
      cachedBytes: 12_400_000,
      expiresAt: new Date(now + 6 * day).toISOString(),
      createdAt: new Date(now - day).toISOString(),
      updatedAt: new Date(now - 3600 * 1000).toISOString(),
    },
    {
      id: 'proj-humidifier-warn',
      userId,
      name: '桌面静音加湿器 320ml',
      ozonProduct: {
        ...defaultProduct,
        title: 'USB桌面静音空气加湿器 320ml 带氛围灯',
        specifications: '水箱: 320ml; 噪音: ≤28dB; 供电: Type-C',
      },
      references: [
        {
          id: 'ref-hum-1',
          assetId: 'ref-hum-1',
          fileName: 'humidifier.png',
          mimeType: 'image/png',
          fileSize: 380_000,
          previewUrl: heroAux2,
          role: 'same_product',
          memberIds: [],
          isMainAnchor: true,
        },
      ],
      userDirection: '',
      heroCount: 2,
      detailCount: 1,
      advancedMode: false,
      analysis: null,
      runStatus: 'COMPLETED',
      sections: safeSections.slice(0, 2).map((s, idx) => ({
        ...s,
        id: `sec-hum-${idx}`,
        editableCopy: 'УВЛАЖНИТЕЛЬ 320 МЛ\nТихая работа до 28 дБ\nМягкая подсветка',
      })),
      coverImageUrl: heroAux2,
      isCachedLocally: true,
      cachedBytes: 8_150_000,
      expiresAt: new Date(now + 30 * 3600 * 1000).toISOString(), // <= 48h warning!
      createdAt: new Date(now - 5.7 * day).toISOString(),
      updatedAt: new Date(now - 5 * day).toISOString(),
    },
    {
      id: 'proj-bedding-expired',
      userId,
      name: '纯棉四件套（超期本地可读）',
      ozonProduct: {
        ...defaultProduct,
        title: '100%长绒棉磨毛四件套 200x220cm',
        specifications: '面料: 100%纯棉; 适用床型: 1.8m床',
      },
      references: [
        {
          id: 'ref-bed-1',
          assetId: 'ref-bed-1',
          fileName: 'bedding.png',
          mimeType: 'image/png',
          fileSize: 510_000,
          previewUrl: heroAux1,
          role: 'same_product',
          memberIds: [],
          isMainAnchor: true,
        },
      ],
      userDirection: '',
      heroCount: 2,
      detailCount: 0,
      advancedMode: false,
      analysis: null,
      runStatus: 'COMPLETED',
      sections: safeSections.slice(0, 2).map((s, idx) => ({
        ...s,
        id: `sec-bed-${idx}`,
        editableCopy: 'ПОСТЕЛЬНОЕ БЕЛЬЁ 100% ХЛОПОК\nДышащая мягкая ткань\nЕвро размер 200×220',
      })),
      coverImageUrl: heroAux1,
      isCachedLocally: true,
      cachedBytes: 5_520_000,
      expiresAt: new Date(now - 2 * day).toISOString(), // >7 days expired, cached locally!
      createdAt: new Date(now - 9 * day).toISOString(),
      updatedAt: new Date(now - 8 * day).toISOString(),
    },
  ];
}

export function createInitialSandboxState(): SandboxState {
  const now = Date.now();
  const userId = 'usr-demo-001';
  return {
    user: {
      id: userId,
      phone: '13812348888',
      maskedPhone: '138****8888',
    },
    quota: {
      availableQuota: 48,
      frozenQuota: 0,
      totalGenerated: 312,
    },
    ledger: [
      {
        id: 'led-1',
        createdAt: new Date(now - 2 * 24 * 3600 * 1000).toISOString(),
        changeType: 'redeem',
        deltaAvailable: 50,
        deltaFrozen: 0,
        balanceAfter: 51,
        description: '兑换【50张热销基础包】',
      },
      {
        id: 'led-2',
        createdAt: new Date(now - 3600 * 1000).toISOString(),
        changeType: 'deduct',
        deltaAvailable: -3,
        deltaFrozen: 0,
        balanceAfter: 48,
        description: '成图落盘扣费（3张）',
        projectName: '不锈钢保温杯 500ml',
        imageIndex: 3,
      },
    ],
    projects: buildInitialProjects(userId),
    announcements: [
      {
        id: 'ann-1',
        title: '3月系统例行维护通知',
        bodyMd: '系统将于 **3月5日 02:00 - 02:30** 进行例行升级维护，期间生图服务暂停，请提前导出成品图。',
        level: 'warning',
        displayMode: 'banner',
        isPinned: true,
        startsAt: new Date(now - 86400 * 1000).toISOString(),
        endsAt: new Date(now + 10 * 86400 * 1000).toISOString(),
      },
      {
        id: 'ann-2',
        title: 'Ozon 3:4 详情图俄语排版引擎已升级',
        bodyMd: '本次更新优化了俄语西里尔字母标题对齐与组合套装成员展示清晰度，失败图片依然自动全额退还额度。',
        level: 'info',
        displayMode: 'inbox',
        isPinned: false,
        startsAt: new Date(now - 3 * 86400 * 1000).toISOString(),
        endsAt: new Date(now + 20 * 86400 * 1000).toISOString(),
      },
    ],
    supportGroups: [
      {
        id: 'sg-1',
        name: '卖家售后1群',
        tag: '官方答疑',
        description: '扫码加入 Bear Ozon 卖家售后群，获取兑换码核销指导与出图构图建议。',
        joinStatus: 'open',
        qrPublicUrl: 'https://xiongzhanggui.example.com/wechat-group/seller-1?v=1',
        sortOrder: 1,
        updatedAt: new Date(now).toISOString(),
      },
      {
        id: 'sg-2',
        name: 'Ozon选品交流群',
        tag: '运营交流',
        description: '聚焦 Ozon 俄罗斯本土与跨境高潜类目选品及详情页转化经验分享。',
        joinStatus: 'open',
        qrPublicUrl: 'https://xiongzhanggui.example.com/wechat-group/ozon-select?v=1',
        sortOrder: 2,
        updatedAt: new Date(now).toISOString(),
      },
      {
        id: 'sg-3',
        name: '卖家交流2群',
        tag: '备用群',
        description: '当前群成员已满，请优先选择上方开放加入的售后群。',
        joinStatus: 'full',
        qrPublicUrl: 'https://xiongzhanggui.example.com/wechat-group/seller-2?v=1',
        sortOrder: 3,
        updatedAt: new Date(now).toISOString(),
      },
    ],
    updateInfo: {
      available: false,
      currentVersion: '1.0.0',
      latestVersion: '1.0.0',
      notes: '',
      isForce: false,
    },
    usedCodes: [],
  };
}

export function loadSandboxState(): SandboxState {
  try {
    const raw = window.localStorage.getItem(SANDBOX_STORAGE_KEY);
    if (!raw) {
      const initial = createInitialSandboxState();
      saveSandboxState(initial);
      return initial;
    }
    return JSON.parse(raw) as SandboxState;
  } catch {
    return createInitialSandboxState();
  }
}

export function saveSandboxState(state: SandboxState): void {
  try {
    window.localStorage.setItem(SANDBOX_STORAGE_KEY, JSON.stringify(state));
  } catch {
    // Ignore storage limit in constrained browsers
  }
}

export function sandboxRedeemCode(state: SandboxState, rawCode: string): { next: SandboxState; result: RedeemResult } {
  const formatted = formatRedemptionCode(rawCode);
  if (!isCompleteRedemptionCode(formatted)) {
    throw new Error('请输入完整的 16 位兑换码（XXXX-XXXX-XXXX-XXXX）');
  }
  if (state.usedCodes.includes(formatted)) {
    throw new Error('该兑换码已使用或已作废');
  }

  const addedQuota = formatted.startsWith('PACK') ? 100 : 30;
  const packageName = addedQuota === 100 ? '30元上新大包' : '10元基础体验包';
  const newBalance = state.quota.availableQuota + addedQuota;

  const ledgerItem: QuotaLedgerItem = {
    id: `led-${Date.now()}`,
    createdAt: new Date().toISOString(),
    changeType: 'redeem',
    deltaAvailable: addedQuota,
    deltaFrozen: 0,
    balanceAfter: newBalance,
    description: `兑换【${packageName}】(${formatted.slice(0, 4)}-****-${formatted.slice(-4)})`,
  };

  const next: SandboxState = {
    ...state,
    quota: {
      ...state.quota,
      availableQuota: newBalance,
    },
    ledger: [ledgerItem, ...state.ledger],
    usedCodes: [...state.usedCodes, formatted],
  };

  return {
    next,
    result: {
      packageName,
      addedQuota,
      availableQuota: newBalance,
    },
  };
}

export function sandboxAnalyzeProject(
  state: SandboxState,
  project: ProjectRecord,
): { next: SandboxState; analysis: OzonAnalysisResult } {
  if (state.quota.availableQuota < 1) {
    throw new Error('ZERO_QUOTA_BLOCKED: 当前可用额度为 0，请先输入兑换码激活额度');
  }
  const prevCount = project.analysis?.reanalyzeCount ?? -1;
  const nextCount = prevCount < 0 ? 0 : prevCount + 1;
  if (nextCount > 3) {
    throw new Error('单个作品最多允许免费重新识别 3 次');
  }

  const productName = project.ozonProduct.title.trim() || project.name || 'Ozon 精选商品';
  const analysis: OzonAnalysisResult = {
    productName,
    category: 'Ozon 跨境热销类目',
    visibleStructureSummary: `共识别 ${project.references.length} 张参考图，主图锚点轮廓清晰，主体比例协调`,
    uncertainties:
      project.ozonProduct.specifications.trim().length > 10
        ? []
        : ['部分细小规格参数尚未补充，建议在左侧资料区完善后出图更精准'],
    facts: [
      { sourceId: 'title', label: '商品名称', value: productName.slice(0, 28) },
      {
        sourceId: 'sale',
        label: '售卖规格',
        value:
          project.ozonProduct.saleMode === 'bundle'
            ? `1套（含${project.ozonProduct.bundleMembers.length}个成员）`
            : project.ozonProduct.saleMode === 'multipack'
              ? `${project.ozonProduct.multipackMember.quantity}${project.ozonProduct.multipackMember.unit}`
              : project.ozonProduct.saleQuantity || '未知（不默认1件）',
      },
    ],
    sellingPoints: [
      {
        id: 'sp-1',
        category: 'usage_scene',
        buyerNeed: '日常高频使用顺手稳固',
        feature: '主体轮廓清晰、人体工学适配',
        benefit: '开箱即用，通勤与居家场景都能轻松拿取',
        priority: 'high',
      },
      {
        id: 'sp-2',
        category: 'material_craft',
        buyerNeed: '耐用材质无异味',
        feature: '表面工艺细腻、结构衔接紧实',
        benefit: '长期使用不易变形磨损，质感更耐看',
        priority: 'high',
      },
      {
        id: 'sp-3',
        category: 'spec_capacity',
        buyerNeed: '明确尺寸与配件数量',
        feature: '严格对齐卖点与规格边界',
        benefit: '买家下单前直观了解真实尺寸与件数',
        priority: 'medium',
      },
    ],
    suggestedRoles: project.references.map((r, idx) => ({
      refId: r.id,
      role: idx === 0 ? 'same_product' : r.role,
    })),
    reanalyzeCount: nextCount,
    maxReanalyze: 3,
  };

  const nextProjects = state.projects.map((p) =>
    p.id === project.id ? { ...p, analysis, updatedAt: new Date().toISOString() } : p,
  );
  const exists = state.projects.some((p) => p.id === project.id);
  const finalProjects = exists ? nextProjects : [{ ...project, analysis }, ...state.projects];

  return {
    next: { ...state, projects: finalProjects },
    analysis,
  };
}

export function buildPlannedSections(project: ProjectRecord): ProjectSection[] {
  const totalHero = project.heroCount;
  const totalDetail = project.detailCount;
  const baseName = project.ozonProduct.title.trim() || project.name || 'Товар Ozon';
  const refNames = project.references.map((r) => r.fileName);
  const refIds = project.references.map((r) => r.id);

  const auxShotRoles = ['usage_scene', 'spec_and_contents', 'feature_benefit', 'state_or_comparison', 'detail_closeup'];
  const sections: ProjectSection[] = [];
  for (let i = 0; i < totalHero; i += 1) {
    const isMain = i === 0;
    const shotRole = isMain ? 'hero_poster' : auxShotRoles[(i - 1) % auxShotRoles.length];
    sections.push({
      id: `sec-${project.id}-h-${i}`,
      orderIndex: i,
      kind: 'HERO',
      imageRole: isMain ? 'catalog_main' : 'catalog_aux',
      shotRole,
      title: isMain ? '主图 · 核心卖点海报' : `附图 ${i + 1} · 场景与细节展示`,
      objective: isMain
        ? `呈现 ${baseName} 立体质感与核心卖点，提升 Ozon 搜索点击率`
        : `从多角度/细节补充说明 ${baseName} 使用体验与品质保障`,
      buyerQuestion: isMain ? '这个商品的核心亮点与规格是什么？' : '实物做工细节与使用场景如何？',
      editableCopy: isMain
        ? `${baseName.slice(0, 22).toUpperCase()}\nВысокое качество · Быстрая доставка`
        : `ПРЕИМУЩЕСТВО №${i + 1}\nУдобно и надёжно каждый день`,
      userOverrideNote: '',
      referenceAssetIds: refIds.slice(0, 2),
      referenceFileNames: refNames.slice(0, 2),
      saleQuantityNote:
        project.ozonProduct.saleMode === 'bundle'
          ? '1套'
          : project.ozonProduct.saleQuantity || '按商品资料核验',
      factsTags: ['Ozon 3:4', 'Стандарт', 'ru-RU'],
      status: 'pending',
      versions: [],
    });
  }

  for (let j = 0; j < totalDetail; j += 1) {
    sections.push({
      id: `sec-${project.id}-d-${j}`,
      orderIndex: totalHero + j,
      kind: 'DETAIL',
      imageRole: 'rich_detail',
      shotRole: j === 0 ? 'spec_and_contents' : 'feature_benefit',
      title: `详情图 ${j + 1} · 富文本深度解析`,
      objective: `详细拆解 ${baseName} 材质结构、尺寸参数与售后保障`,
      buyerQuestion: '具体的尺寸参数、包装清单与使用注意事项是什么？',
      editableCopy: `ПОДРОБНЫЕ ХАРАКТЕРИСТИКИ\nПроверенные материалы · Официальный стандарт`,
      userOverrideNote: '',
      referenceAssetIds: refIds.slice(0, 2),
      referenceFileNames: refNames.slice(0, 2),
      saleQuantityNote: project.ozonProduct.saleQuantity || '按商品资料核验',
      factsTags: ['Rich Content', '3:4'],
      status: 'pending',
      versions: [],
    });
  }

  return sections;
}

export function formatAuthPhone(phone: string): UserProfile {
  return {
    id: 'usr-demo-001',
    phone,
    maskedPhone: maskPhone(phone),
  };
}

export const sandboxApi = {
  async sendSmsCode(_phone: string, _purpose: 'register' | 'reset_password'): Promise<{ cooldownSeconds: number }> {
    return { cooldownSeconds: 60 };
  },

  async login(phone: string, password: string): Promise<{ user: UserProfile; accessToken: string }> {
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

  async register(phone: string, smsCode: string, _password: string): Promise<{ user: UserProfile; accessToken: string }> {
    if (smsCode.trim().length !== 6) {
      throw new Error('请输入 6 位阿里云短信验证码');
    }
    const state = loadSandboxState();
    const user = formatAuthPhone(phone);
    saveSandboxState({
      ...state,
      user,
      quota: { availableQuota: 0, frozenQuota: 0, totalGenerated: 0 },
      ledger: [],
    });
    await tauriBridge.saveTokens({
      userId: user.id,
      accessToken: 'demo-access-token',
      refreshToken: 'demo-refresh-token',
    });
    return { user, accessToken: 'demo-access-token' };
  },

  async resetPassword(_phone: string, smsCode: string, _newPassword: string): Promise<void> {
    if (smsCode.trim().length !== 6) {
      throw new Error('请输入 6 位短信验证码');
    }
  },

  async changePassword(oldPassword: string, newPassword: string): Promise<void> {
    if (!oldPassword || oldPassword === newPassword) {
      throw new Error('新密码不能与原密码相同');
    }
  },

  async logout(): Promise<void> {
    const state = loadSandboxState();
    saveSandboxState({ ...state, user: null });
  },

  async getBootstrapData(): Promise<{
    quota: QuotaSummary;
    ledger: QuotaLedgerItem[];
    projects: ProjectRecord[];
    announcements: AnnouncementItem[];
    supportGroups: SupportGroupItem[];
    updateInfo: AppUpdateInfo;
  }> {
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
    return loadSandboxState().projects.find((p) => p.id === projectId) ?? null;
  },

  async redeemCode(code: string): Promise<{ result: RedeemResult; quota: QuotaSummary; ledger: QuotaLedgerItem[] }> {
    const state = loadSandboxState();
    const { next, result } = sandboxRedeemCode(state, code);
    saveSandboxState(next);
    return { result, quota: next.quota, ledger: next.ledger };
  },

  async analyzeProject(project: ProjectRecord): Promise<{ analysis: OzonAnalysisResult; project: ProjectRecord }> {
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

    return { project: updatedProject, quota: next.quota, ledger: next.ledger };
  },

  async getQuotaSnapshot(): Promise<{ quota: QuotaSummary; ledger: QuotaLedgerItem[] }> {
    const s = loadSandboxState();
    return { quota: s.quota, ledger: s.ledger };
  },

  async submitWaitingAnswer(
    project: ProjectRecord,
    payload: { answer?: string; skip?: boolean },
  ): Promise<ProjectRecord> {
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

  async deleteProjectCloud(projectId: string): Promise<ProjectRecord[]> {
    const state = loadSandboxState();
    const projects = state.projects.filter((p) => p.id !== projectId);
    saveSandboxState({ ...state, projects });
    return projects;
  },

  async refreshSupportGroups(): Promise<SupportGroupItem[]> {
    const state = loadSandboxState();
    const refreshed = state.supportGroups.map((g) => ({
      ...g,
      qrPublicUrl: `${g.qrPublicUrl.split('?')[0]}?t=${Date.now()}`,
      updatedAt: new Date().toISOString(),
    }));
    saveSandboxState({ ...state, supportGroups: refreshed });
    return refreshed;
  },
};
