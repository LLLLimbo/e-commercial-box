import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest';
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { invoke } from '@tauri-apps/api/core';
import { TOOLBOX_REGISTRY, getActiveToolModules, getToolModuleById } from '@/tools/registry';
import { formatRedemptionCode, isCompleteRedemptionCode, maskPhone } from '@/utils/format';
import { evaluateRetention } from '@/utils/retention';
import { findForbiddenTechnicalLeak } from '@/utils/validation';
import { createInitialSandboxState, sandboxAnalyzeProject } from '@/services/mockSandbox';
import { buildExportTargetPath, tauriBridge } from '@/services/tauriBridge';
import {
  DEFAULT_API_BASE_URL,
  isLiveBackendConfigured,
  resolveApiBaseUrl,
} from '@/services/httpTransport';
import {
  applyBackendRefineResult,
  applyBackendRunDTO,
  applyBackendRunEvent,
  assertSanitizedPayload,
  fromBackendOzonProduct,
  fromBackendProjectDetail,
  fromBackendUpdateResponse,
  shouldSubscribeLiveRun,
  toBackendOzonProduct,
} from '@/services/apiMappers';

vi.mock('@tauri-apps/api/core', () => ({
  invoke: vi.fn(),
}));
import { OzonCreationStudio } from '@/components/OzonCreationStudio';
import { AdvancedCopyConfirmView } from '@/components/AdvancedCopyConfirmView';
import { ResultStudioView } from '@/components/ResultStudioView';
import { QuotaCenterView } from '@/components/QuotaCenterView';
import { SettingsView } from '@/components/SettingsView';
import { SupportGroupModal } from '@/components/SupportGroupModal';
import { HistoryLibraryView } from '@/components/HistoryLibraryView';
import type { ProjectRecord } from '@/types/domain';

function makeSampleProject(overrides: Partial<ProjectRecord> = {}): ProjectRecord {
  const now = Date.now();
  return {
    id: 'proj-test-1',
    userId: 'usr-1',
    name: '测试保温杯',
    ozonProduct: {
      title: '304不锈钢保温杯 500ml',
      specifications: '容量: 500ml; 材质: 304不锈钢',
      saleMode: 'regular',
      saleQuantity: '1件',
      multipackMember: { id: 'm-1', name: '保温杯', quantity: 2, unit: '个' },
      bundleMembers: [
        { id: 'b-1', name: '杯体', quantity: 1, unit: '个' },
        { id: 'b-2', name: '杯套', quantity: 1, unit: '个' },
      ],
    },
    references: [
      {
        id: 'ref-1',
        fileName: 'cup.png',
        mimeType: 'image/png',
        fileSize: 102400,
        previewUrl: 'data:image/png;base64,iVBORw0KGgo=',
        role: 'same_product',
        memberIds: [],
        isMainAnchor: true,
      },
    ],
    userDirection: '',
    heroCount: 5,
    detailCount: 0,
    advancedMode: false,
    analysis: null,
    runStatus: 'COMPLETED',
    sections: [
      {
        id: 'sec-1',
        orderIndex: 0,
        kind: 'HERO',
        imageRole: 'catalog_main',
        title: '主图 · 核心卖点',
        objective: '突出 500ml 容量与 12 小时保温',
        buyerQuestion: '容量多少？',
        editableCopy: 'ТЕРМОС 500 МЛ\nДержит тепло 12 часов',
        userOverrideNote: '',
        referenceAssetIds: ['ref-1'],
        referenceFileNames: ['cup.png'],
        saleQuantityNote: '1件',
        factsTags: ['500 мл'],
        status: 'ready',
        currentAssetId: 'ast-1',
        versions: [
          {
            assetId: 'ast-1',
            versionNumber: 1,
            imageUrl: 'data:image/png;base64,iVBORw0KGgo=',
            isCached: true,
            width: 900,
            height: 1200,
            ratioValid: true,
            createdAt: new Date(now).toISOString(),
          },
        ],
      },
    ],
    isCachedLocally: true,
    cachedBytes: 2_000_000,
    expiresAt: new Date(now + 5 * 24 * 3600 * 1000).toISOString(),
    createdAt: new Date(now).toISOString(),
    updatedAt: new Date(now).toISOString(),
    ...overrides,
  };
}

describe('Tool Registry', () => {
  it('registers ozon-detail-studio as active and expansion slots as coming_soon', () => {
    const active = getActiveToolModules();
    expect(active).toHaveLength(1);
    expect(active[0].id).toBe('ozon-detail-studio');
    expect(getToolModuleById('ozon-pricing')?.status).toBe('coming_soon');
    expect(getToolModuleById('ozon-listing-seo')?.status).toBe('coming_soon');
    expect(TOOLBOX_REGISTRY.every((m) => m.baseRoute.startsWith('/ozon-'))).toBe(true);
  });
});

describe('Redemption Code Formatting & Pure Quota Center', () => {
  it('auto-formats lowercase and spaced input into XXXX-XXXX-XXXX-XXXX', () => {
    expect(formatRedemptionCode('ozon 2026 demo pack')).toBe('OZON-2026-DEMO-PACK');
    expect(formatRedemptionCode('ab12-cd34ef56gh78extra')).toBe('AB12-CD34-EF56-GH78');
    expect(isCompleteRedemptionCode('OZON-2026-DEMO-PACK')).toBe(true);
    expect(isCompleteRedemptionCode('OZON-2026')).toBe(false);
    expect(maskPhone('13812348888')).toBe('138****8888');
  });

  it('renders QuotaCenter without any purchase/payment links and formats typed code', () => {
    const onRedeem = vi.fn().mockResolvedValue({
      packageName: '10元基础体验包',
      addedQuota: 30,
      availableQuota: 78,
    });
    render(
      <QuotaCenterView
        quota={{ availableQuota: 48, frozenQuota: 2, totalGenerated: 100 }}
        ledger={[]}
        onRedeem={onRedeem}
      />,
    );

    const input = screen.getByPlaceholderText(/XXXX-XXXX-XXXX-XXXX/) as HTMLInputElement;
    fireEvent.change(input, { target: { value: 'pack 2026 test 0001' } });
    expect(input.value).toBe('PACK-2026-TEST-0001');

    // Pure redemption redline: no purchase or payment buttons/links
    const bodyText = document.body.textContent || '';
    expect(bodyText).not.toMatch(/立即购买|去支付|支付宝|微信支付|充值下单/);
  });
});

describe('Zero-Quota Interception', () => {
  it('blocks free AI analysis when quota is 0 and intercepts studio CTA to open redeem modal', () => {
    const state = createInitialSandboxState();
    state.quota.availableQuota = 0;
    const project = makeSampleProject();

    expect(() => sandboxAnalyzeProject(state, project)).toThrow(/ZERO_QUOTA_BLOCKED/);

    const onOpenRedeem = vi.fn();
    const onStartRun = vi.fn().mockResolvedValue(undefined);
    render(
      <OzonCreationStudio
        project={project}
        quota={{ availableQuota: 0, frozenQuota: 0, totalGenerated: 0 }}
        analyzing={false}
        startingRun={false}
        onChangeProject={vi.fn()}
        onAnalyze={vi.fn().mockResolvedValue(undefined)}
        onStartRun={onStartRun}
        onOpenRedeem={onOpenRedeem}
      />,
    );

    expect(screen.getByTestId('budget-bar').textContent).toContain('当前可用额度为 0，请先输入兑换码激活额度');
    fireEvent.click(screen.getByRole('button', { name: '输入兑换码激活额度' }));
    expect(onOpenRedeem).toHaveBeenCalledTimes(1);
    expect(onStartRun).not.toHaveBeenCalled();
  });
});

describe('7-Day 4-Tier Retention & Read-Only Mode', () => {
  it('computes all 4 tiers accurately', () => {
    const now = Date.UTC(2026, 11, 1, 12, 0, 0);
    const h = 3600 * 1000;

    expect(evaluateRetention(new Date(now + 96 * h).toISOString(), true, now).tier).toBe('safe');
    expect(evaluateRetention(new Date(now + 24 * h).toISOString(), true, now).tier).toBe('warning');

    const expCached = evaluateRetention(new Date(now - 2 * h).toISOString(), true, now);
    expect(expCached.tier).toBe('expired_cached');
    expect(expCached.isReadOnly).toBe(true);

    const expUncached = evaluateRetention(new Date(now - 2 * h).toISOString(), false, now);
    expect(expUncached.tier).toBe('expired_uncached');
    expect(expUncached.isReadOnly).toBe(true);
  });

  it('disables refinement actions and shows read-only banner when project is over 7 days', () => {
    const expiredProject = makeSampleProject({
      expiresAt: new Date(Date.now() - 24 * 3600 * 1000).toISOString(),
      isCachedLocally: true,
    });

    render(
      <ResultStudioView
        project={expiredProject}
        onBackToLibrary={vi.fn()}
        onCloneNewSet={vi.fn()}
        onRegenerateSection={vi.fn().mockResolvedValue(undefined)}
        onActivateVersion={vi.fn().mockResolvedValue(undefined)}
      />,
    );

    expect(screen.getByTestId('retention-badge').textContent).toContain('云端已过期 · 本地只读');
    expect(screen.getByTestId('readonly-notice').textContent).toContain('已转为只读模式');
    expect(screen.getByRole('button', { name: /换构图重新生成/ })).toBeDisabled();
    expect(screen.getByRole('button', { name: /按要求修改/ })).toBeDisabled();
    expect(screen.getByRole('button', { name: /按原方案重新生成/ })).toBeDisabled();
    expect(screen.getByRole('button', { name: /再生成一套/ })).toBeDisabled();
  });
});

describe('Advanced Mode Zero-Prompt Security Assertion', () => {
  it('renders desensitized Russian copy and WAITING_INPUT card without leaking any Prompt/Rule terms', () => {
    const waitingProject = makeSampleProject({
      advancedMode: true,
      runStatus: 'WAITING_INPUT',
      waitingQuestion: {
        id: 'q1',
        promptText: '您要求标注保温时长，但资料中未找到准确小时数，请补充或按现有信息继续。',
      },
    });

    const { container } = render(
      <AdvancedCopyConfirmView
        project={waitingProject}
        submitting={false}
        onBackToStudio={vi.fn()}
        onSubmitAnswer={vi.fn().mockResolvedValue(undefined)}
        onConfirmCopy={vi.fn().mockResolvedValue(undefined)}
      />,
    );

    const renderedText = container.textContent || '';
    expect(renderedText).toContain('您要求标注保温时长');
    expect(renderedText).toContain('画面俄语文案（可编辑');
    expect(findForbiddenTechnicalLeak(renderedText)).toBeNull();
  });
});

describe('Theme Switching & Support Group Modal', () => {
  beforeEach(() => {
    document.documentElement.setAttribute('data-theme', 'light');
  });

  it('triggers theme switch callbacks for light, dark, and system', async () => {
    const onChangeTheme = vi.fn();
    render(
      <SettingsView
        user={{ id: 'usr-1', phone: '13812348888', maskedPhone: '138****8888' }}
        theme="light"
        onChangeTheme={onChangeTheme}
        onCheckUpdates={vi.fn().mockResolvedValue(undefined)}
        onLogout={vi.fn()}
      />,
    );

    await waitFor(() => {
      expect(screen.getByText(/总占用：/)).toBeInTheDocument();
    });

    fireEvent.click(screen.getByRole('button', { name: '深色模式' }));
    expect(onChangeTheme).toHaveBeenCalledWith('dark');

    fireEvent.click(screen.getByRole('button', { name: '跟随系统' }));
    expect(onChangeTheme).toHaveBeenCalledWith('system');
  });

  it('renders support group QR modal with refresh action', async () => {
    const onRefreshQr = vi.fn().mockResolvedValue(undefined);
    render(
      <SupportGroupModal
        group={{
          id: 'sg-1',
          name: '卖家售后1群',
          tag: '官方答疑',
          description: '扫码加入售后群',
          joinStatus: 'open',
          qrPublicUrl: 'https://xiongzhanggui.example.com/wechat-group/seller-1',
          sortOrder: 1,
          updatedAt: new Date().toISOString(),
        }}
        onClose={vi.fn()}
        onRefreshQr={onRefreshQr}
      />,
    );

    expect(screen.getByText('卖家售后1群')).toBeInTheDocument();
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: /刷新最新二维码/ }));
    });
    expect(onRefreshQr).toHaveBeenCalledTimes(1);
  });
});

describe('Tauri Export Path Contract', () => {
  afterEach(() => {
    delete (window as unknown as { __TAURI_INTERNALS__?: unknown }).__TAURI_INTERNALS__;
    vi.clearAllMocks();
  });

  it('normalizes targetPath for both zip and folder formats across platforms', () => {
    expect(buildExportTargetPath('/Users/bear/OzonExports/', '保温杯:500ml', 'zip')).toBe(
      '/Users/bear/OzonExports/保温杯_500ml.zip',
    );
    expect(buildExportTargetPath('C:\\Exports\\', '保温杯 500ml', 'folder')).toBe(
      'C:\\Exports\\保温杯 500ml',
    );
  });

  it('passes .zip targetPath and project folder targetPath to Tauri invoke(export_project_images)', async () => {
    (window as unknown as { __TAURI_INTERNALS__?: unknown }).__TAURI_INTERNALS__ = {};
    const mockedInvoke = vi.mocked(invoke);
    mockedInvoke.mockResolvedValue({
      outputPath: '/Users/bear/Exports/保温杯.zip',
      exportedCount: 1,
      heroCount: 1,
      detailCount: 0,
      fetchedFromCloudCount: 0,
      manifestFile: 'README-商品说明.txt',
    });

    const baseReq = {
      userId: 'usr-1',
      projectId: 'proj-1',
      projectName: '保温杯/500ml',
      targetPath: '/Users/bear/Exports',
      cloudExpiresAt: 1999999999,
      productInfo: { title: '保温杯', specifications: '500ml' },
      items: [
        {
          assetId: 'ast-1',
          orderIndex: 0,
          kind: 'HERO' as const,
          imageRole: 'catalog_main',
          title: '主图',
          fileName: '01-catalog_main.png',
        },
      ],
    };

    await tauriBridge.exportProjectImages({ ...baseReq, format: 'zip' });
    expect(mockedInvoke).toHaveBeenNthCalledWith(1, 'export_project_images', {
      request: expect.objectContaining({
        format: 'zip',
        targetPath: '/Users/bear/Exports/保温杯_500ml.zip',
      }),
    });

    await tauriBridge.exportProjectImages({ ...baseReq, format: 'folder' });
    expect(mockedInvoke).toHaveBeenNthCalledWith(2, 'export_project_images', {
      request: expect.objectContaining({
        format: 'folder',
        targetPath: '/Users/bear/Exports/保温杯_500ml',
      }),
    });
  });
});

describe('Stage 6 Live API DTO Mapping & Zero-Prompt Guards', () => {
  it('maps OzonProduct.specifications <-> BackendOzonProduct.attributes bidirectionally', () => {
    const frontendProd = makeSampleProject().ozonProduct;
    frontendProd.saleMode = 'bundle';
    const backendDto = toBackendOzonProduct(frontendProd);
    expect(backendDto.attributes).toBe(frontendProd.specifications);
    expect(backendDto.saleQuantity).toBe('1套');
    expect(backendDto.composition?.kind).toBe('bundle');
    expect(backendDto.composition?.members).toHaveLength(2);

    const roundTripped = fromBackendOzonProduct(backendDto);
    expect(roundTripped.specifications).toBe(frontendProd.specifications);
    expect(roundTripped.saleMode).toBe('bundle');
    expect(roundTripped.bundleMembers).toHaveLength(2);
  });

  it('hydrates BackendProjectDetail, applies RunDTO & SSE events, and enforces zero-prompt assertion', () => {
    const detail = {
      id: '550e8400-e29b-41d4-a716-446655440000',
      name: '不锈钢保温杯',
      ozonProduct: {
        title: '304保温杯',
        attributes: '容量 500ml',
        saleQuantity: '1件',
      },
      ozonReferences: [{ assetId: 'ast-ref-1', role: 'same_product' }],
      userDirection: '极简背景',
      heroCount: 2,
      detailCount: 0,
      advancedMode: true,
      briefCache: {
        productName: '不锈钢保温杯',
        category: '水杯',
        uncertainties: [],
        ozonAnalysis: {
          identity: '圆柱形保温杯',
          facts: [{ claim: '500 мл', sourceId: 'spec', kind: 'specification' }],
        },
      },
      reanalyzeCount: 1,
      isReadonly: false,
      remainingDays: 6,
      expiresAt: new Date(Date.now() + 6 * 86400 * 1000).toISOString(),
      createdAt: new Date().toISOString(),
      updatedAt: new Date().toISOString(),
      sections: [
        {
          id: 'sec-api-1',
          orderIndex: 0,
          kind: 'HERO' as const,
          imageRole: 'catalog_main' as const,
          title: '主图',
          objective: '展示容量与锁温',
          buyerQuestion: '容量多少？',
          editableCopy: 'ТЕРМОС 500 МЛ',
          userOverrideNote: '',
          referenceAssetIds: ['ast-ref-1'],
        },
      ],
      assets: [
        {
          id: 'ast-ref-1',
          projectId: '550e8400-e29b-41d4-a716-446655440000',
          kind: 'source_main' as const,
          sortOrder: 0,
          versionNumber: 1,
          isActive: true,
          fileName: 'cup.png',
          mimeType: 'image/png',
          fileSize: 120000,
          width: 900,
          height: 1200,
          ratioValid: true,
          expiresAt: new Date(Date.now() + 6 * 86400 * 1000).toISOString(),
          createdAt: new Date().toISOString(),
        },
      ],
    };

    expect(() => assertSanitizedPayload(detail)).not.toThrow();
    const proj = fromBackendProjectDetail(detail, 'usr-1', { 'ast-ref-1': 'https://cdn.example/cup.png' });
    expect(proj.ozonProduct.specifications).toBe('容量 500ml');
    expect(proj.analysis?.reanalyzeCount).toBe(1);

    const runningProj = applyBackendRunDTO(proj, {
      id: 'run-1',
      projectId: proj.id,
      status: 'RUNNING',
      stage: 'GENERATE',
      images: [
        {
          sectionId: 'sec-api-1',
          orderIndex: 0,
          kind: 'HERO',
          imageRole: 'catalog_main',
          title: '主图',
          state: 'generating',
        },
      ],
      createdAt: new Date().toISOString(),
      updatedAt: new Date().toISOString(),
    });
    expect(runningProj.sections[0].status).toBe('generating');

    const failedProj = applyBackendRunEvent(runningProj, {
      type: 'image_failed',
      runId: 'run-1',
      status: 'PARTIAL',
      stage: 'GENERATE',
      sectionId: 'sec-api-1',
      error: '上游超时',
      noCharge: true,
      timestamp: new Date().toISOString(),
    });
    expect(failedProj.sections[0].status).toBe('failed');
    expect(failedProj.sections[0].errorNoCharge).toBe(true);

    expect(() =>
      assertSanitizedPayload({ leaked: 'dispatchedPrompt should never appear' }),
    ).toThrow(/Security assertion failed/);

    expect(fromBackendUpdateResponse(null, '1.0.0').available).toBe(false);
    const upd = fromBackendUpdateResponse(
      {
        version: '1.1.0',
        notes: 'Fix',
        pub_date: '2026-12-02T00:00:00Z',
        url: 'https://oss.example/app.msi',
        signature: 'sig',
        isForce: true,
        minRequiredVersion: '1.0.5',
      },
      '1.0.0',
    );
    expect(upd.available).toBe(true);
    expect(upd.isForce).toBe(true);
  });

  it('applies RefineResult DTO directly and subscribes live SSE on PENDING & RUNNING', () => {
    expect(shouldSubscribeLiveRun('PENDING', true)).toBe(true);
    expect(shouldSubscribeLiveRun('RUNNING', true)).toBe(true);
    expect(shouldSubscribeLiveRun('COMPLETED', true)).toBe(false);
    expect(shouldSubscribeLiveRun('PENDING', false)).toBe(false);

    const baseProj = makeSampleProject();
    const refined = applyBackendRefineResult(baseProj, {
      sectionId: 'sec-1',
      downloadUrl: 'https://cdn.example/refined-v2.png',
      asset: {
        id: 'ast-refined-v2',
        projectId: baseProj.id,
        sectionId: 'sec-1',
        kind: 'generated',
        sortOrder: 0,
        versionNumber: 2,
        isActive: true,
        fileName: 'refined.png',
        mimeType: 'image/png',
        fileSize: 256000,
        width: 900,
        height: 1200,
        ratioValid: true,
        expiresAt: baseProj.expiresAt,
        createdAt: new Date().toISOString(),
      },
    });

    const sec = refined.sections[0];
    expect(sec.currentAssetId).toBe('ast-refined-v2');
    expect(sec.versions).toHaveLength(2);
    expect(sec.versions[1].imageUrl).toBe('https://cdn.example/refined-v2.png');
    expect(sec.status).toBe('ready');
  });

  it('handles async queued single-image refine RunDTO, SSE transitions, and non-blocking ResultStudioView', () => {
    const baseProj = makeSampleProject({
      runId: 'run-create-done',
      runStatus: 'COMPLETED',
      sections: [
        ...makeSampleProject().sections,
        {
          id: 'sec-2',
          orderIndex: 1,
          kind: 'DETAIL',
          imageRole: 'rich_detail',
          title: '详情 · 保温结构',
          objective: '展示内胆结构',
          buyerQuestion: '内胆材质？',
          editableCopy: 'Нержавеющая сталь 304',
          userOverrideNote: '',
          referenceAssetIds: ['ref-1'],
          referenceFileNames: ['cup.png'],
          saleQuantityNote: '1件',
          factsTags: ['304'],
          status: 'ready',
          currentAssetId: 'ast-2',
          versions: [
            {
              assetId: 'ast-2',
              versionNumber: 1,
              imageUrl: 'data:image/png;base64,iVBORw0KGgo=',
              isCached: true,
              width: 900,
              height: 1200,
              ratioValid: true,
              createdAt: new Date().toISOString(),
            },
          ],
        },
      ],
    });

    const queuedProj = applyBackendRunDTO(baseProj, {
      id: 'run-repaint-1',
      projectId: baseProj.id,
      runType: 'repaint',
      targetSectionId: 'sec-1',
      status: 'PENDING',
      stage: 'QUEUED',
      queuePosition: 2,
      images: [
        {
          sectionId: 'sec-1',
          orderIndex: 0,
          kind: 'HERO',
          imageRole: 'catalog_main',
          title: '主图 · 核心卖点',
          state: 'pending',
        },
      ],
      createdAt: new Date().toISOString(),
      updatedAt: new Date().toISOString(),
    });

    expect(queuedProj.runId).toBe('run-create-done');
    expect(queuedProj.runStatus).toBe('COMPLETED');
    expect(queuedProj.sections[0].status).toBe('queued');
    expect(queuedProj.sections[0].activeRunId).toBe('run-repaint-1');
    expect(queuedProj.sections[0].queuePosition).toBe(2);
    expect(queuedProj.sections[1].status).toBe('ready');

    const { rerender } = render(
      <ResultStudioView
        project={queuedProj}
        onBackToLibrary={vi.fn()}
        onCloneNewSet={vi.fn()}
        onRegenerateSection={vi.fn().mockResolvedValue(undefined)}
        onActivateVersion={vi.fn().mockResolvedValue(undefined)}
      />,
    );

    expect(screen.getByTestId('canvas-queued').textContent).toContain('第 2 位');
    expect(screen.getByRole('button', { name: /排队中 · 第 2 位/ })).toBeDisabled();

    // Switching to section 2 remains completely non-blocking and actionable
    fireEvent.click(screen.getByText('2. 详情'));
    expect(screen.getByRole('button', { name: /按原方案重新生成/ })).toBeEnabled();

    const runningProj = applyBackendRunEvent(queuedProj, {
      type: 'stage_changed',
      runId: 'run-repaint-1',
      status: 'RUNNING',
      stage: 'GENERATE',
      sectionId: 'sec-1',
      timestamp: new Date().toISOString(),
    });
    expect(runningProj.sections[0].status).toBe('generating');
    expect(runningProj.sections[0].queuePosition).toBeUndefined();

    const doneProj = applyBackendRunEvent(runningProj, {
      type: 'image_ready',
      runId: 'run-repaint-1',
      status: 'RUNNING',
      stage: 'GENERATE',
      sectionId: 'sec-1',
      assetId: 'ast-v2',
      downloadUrl: 'https://cdn.example/v2.png',
      width: 900,
      height: 1200,
      ratioValid: true,
      timestamp: new Date().toISOString(),
    });
    expect(doneProj.sections[0].status).toBe('ready');
    expect(doneProj.sections[0].activeRunId).toBeUndefined();
    expect(doneProj.sections[0].currentAssetId).toBe('ast-v2');
    expect(doneProj.sections[0].versions).toHaveLength(2);

    rerender(
      <ResultStudioView
        project={doneProj}
        onBackToLibrary={vi.fn()}
        onCloneNewSet={vi.fn()}
        onRegenerateSection={vi.fn().mockResolvedValue(undefined)}
        onActivateVersion={vi.fn().mockResolvedValue(undefined)}
      />,
    );
    fireEvent.click(screen.getByText('1. 主图'));
    expect(screen.getByRole('button', { name: /换构图重新生成/ })).toBeEnabled();
  });

  it('maps and renders V14 sellingPoints, shotRole badge, and contentWarnings without prompt leak', () => {
    const mapped = fromBackendProjectDetail(
      {
        id: 'proj-v14',
        name: 'V14 桌面收纳盒',
        ozonProduct: { title: 'Органайзер', attributes: '', saleQuantity: '1 шт.' },
        ozonReferences: [],
        userDirection: '',
        heroCount: 2,
        detailCount: 0,
        advancedMode: true,
        briefCache: {
          productName: 'Органайзер',
          category: 'storage',
          uncertainties: [],
          ozonAnalysis: {
            identity: 'acrylic organizer',
            references: [],
            facts: [{ id: 'f1', claim: '3 отсека', sourceId: 'a1', kind: 'appearance' }],
            sellingPoints: [
              {
                id: 'sp1',
                category: 'convenience_storage',
                buyerNeed: '桌面不凌乱',
                feature: '3 分区',
                benefit: '分类收纳文具一目了然',
                priority: 'high',
              },
            ],
          },
        },
        reanalyzeCount: 0,
        isReadonly: false,
        remainingDays: 7,
        expiresAt: new Date(Date.now() + 86400_000).toISOString(),
        createdAt: new Date().toISOString(),
        updatedAt: new Date().toISOString(),
        sections: [
          {
            id: 'sec-v14-1',
            orderIndex: 0,
            kind: 'HERO',
            imageRole: 'catalog_main',
            shotRole: 'hero_poster',
            title: '主图',
            objective: '桌面自然光使用场景',
            buyerQuestion: '能装多少？',
            editableCopy: 'Органайзер\n1 шт.',
            userOverrideNote: '',
            referenceAssetIds: [],
          },
        ],
        assets: [],
      },
      'usr-1',
      {},
    );
    const withWarnings = applyBackendRunDTO(mapped, {
      id: 'run-v14',
      projectId: 'proj-v14',
      status: 'WAITING_PROMPTS',
      stage: 'WAITING_PROMPTS',
      contentWarnings: ['第 2 张建议补充使用场景'],
      sections: [
        {
          id: 'sec-v14-1',
          orderIndex: 0,
          kind: 'HERO',
          imageRole: 'catalog_main',
          shotRole: 'hero_poster',
          title: '主图',
          objective: '桌面自然光使用场景',
          buyerQuestion: '能装多少？',
          editableCopy: 'Органайзер\n1 шт.',
          userOverrideNote: '',
          referenceAssetIds: [],
        },
      ],
      images: [],
      createdAt: new Date().toISOString(),
      updatedAt: new Date().toISOString(),
    });

    expect(withWarnings.analysis?.sellingPoints).toHaveLength(1);
    expect(withWarnings.sections[0].shotRole).toBe('hero_poster');
    expect(withWarnings.contentWarnings).toEqual(['第 2 张建议补充使用场景']);
    expect(findForbiddenTechnicalLeak(JSON.stringify(withWarnings))).toBeNull();

    render(
      <OzonCreationStudio
        project={withWarnings}
        quota={{ availableQuota: 10, frozenQuota: 0, totalGenerated: 0 }}
        analyzing={false}
        startingRun={false}
        onChangeProject={vi.fn()}
        onAnalyze={vi.fn().mockResolvedValue(undefined)}
        onStartRun={vi.fn().mockResolvedValue(undefined)}
        onOpenRedeem={vi.fn()}
      />,
    );
    expect(screen.getByTestId('analysis-selling-points').textContent).toContain('分类收纳文具一目了然');

    render(
      <AdvancedCopyConfirmView
        project={withWarnings}
        submitting={false}
        onBackToStudio={vi.fn()}
        onSubmitAnswer={vi.fn().mockResolvedValue(undefined)}
        onConfirmCopy={vi.fn().mockResolvedValue(undefined)}
      />,
    );
    expect(screen.getByTestId('content-warnings-banner').textContent).toContain('第 2 张建议补充使用场景');
    expect(screen.getByText('场景海报')).toBeInTheDocument();
  });
});

describe('UI Upgrade Interactions & Filtering', () => {
  it('updates live character counters, toggles quick visual tags, and toggles advanced mode switch', () => {
    const baseProj = makeSampleProject({
      ozonProduct: {
        ...makeSampleProject().ozonProduct,
        title: 'ABC',
        specifications: '12345',
      },
      userDirection: '',
      advancedMode: false,
    });
    const onChangeProject = vi.fn();

    render(
      <OzonCreationStudio
        project={baseProj}
        quota={{ availableQuota: 48, frozenQuota: 0, totalGenerated: 0 }}
        analyzing={false}
        startingRun={false}
        onChangeProject={onChangeProject}
        onAnalyze={vi.fn().mockResolvedValue(undefined)}
        onStartRun={vi.fn().mockResolvedValue(undefined)}
        onOpenRedeem={vi.fn()}
      />,
    );

    expect(screen.getByText('3 / 2000字')).toBeInTheDocument();
    expect(screen.getByText('5 / 12000字')).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: '+ 木纹背景' }));
    expect(onChangeProject).toHaveBeenCalledWith(
      expect.objectContaining({ userDirection: '木纹背景' }),
    );

    const switchInput = screen.getByRole('checkbox');
    fireEvent.click(switchInput);
    expect(onChangeProject).toHaveBeenCalledWith(
      expect.objectContaining({ advancedMode: true }),
    );
  });

  it('filters HistoryLibraryView cards by search query and retention filter pills', () => {
    const now = Date.now();
    const projects = [
      makeSampleProject({
        id: 'p-1',
        name: '不锈钢保温杯 500ml',
        runStatus: 'COMPLETED',
        expiresAt: new Date(now + 5 * 86400_000).toISOString(),
      }),
      makeSampleProject({
        id: 'p-2',
        name: '桌面静音加湿器 320ml',
        runStatus: 'RUNNING',
        expiresAt: new Date(now - 86400_000).toISOString(),
      }),
    ];

    render(
      <HistoryLibraryView
        projects={projects}
        onOpenProject={vi.fn()}
        onPullFromCloud={vi.fn()}
        onDeleteProject={vi.fn().mockResolvedValue(undefined)}
        onCreateNew={vi.fn()}
      />,
    );

    expect(screen.getByText('不锈钢保温杯 500ml')).toBeInTheDocument();
    expect(screen.getByText('桌面静音加湿器 320ml')).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: '已超期只读' }));
    expect(screen.queryByText('不锈钢保温杯 500ml')).not.toBeInTheDocument();
    expect(screen.getByText('桌面静音加湿器 320ml')).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: '全部' }));
    const searchInput = screen.getByPlaceholderText('按作品名称搜索...');
    fireEvent.change(searchInput, { target: { value: '保温杯' } });
    expect(screen.getByText('不锈钢保温杯 500ml')).toBeInTheDocument();
    expect(screen.queryByText('桌面静音加湿器 320ml')).not.toBeInTheDocument();
  });
});

describe('API Base URL & Live Mode Resolution', () => {
  it('defaults production builds to https://ecommercialbox.xzg.info when VITE_API_BASE_URL is unset', () => {
    expect(DEFAULT_API_BASE_URL).toBe('https://ecommercialbox.xzg.info');
    expect(resolveApiBaseUrl({ PROD: true, MODE: 'production' })).toBe('https://ecommercialbox.xzg.info');
    expect(resolveApiBaseUrl({ MODE: 'production' })).toBe('https://ecommercialbox.xzg.info');
  });

  it('prefers explicit VITE_API_BASE_URL and strips trailing slashes', () => {
    expect(
      resolveApiBaseUrl({ PROD: true, MODE: 'production', VITE_API_BASE_URL: 'https://custom.example.com///' }),
    ).toBe('https://custom.example.com');
  });

  it('preserves relative proxy path in local development when VITE_API_BASE_URL is unset', () => {
    expect(resolveApiBaseUrl({ PROD: false, MODE: 'development' })).toBe('');
  });

  it('enables live backend in production unless test or mock override is active', () => {
    expect(isLiveBackendConfigured({ PROD: true, MODE: 'production' })).toBe(true);
    expect(isLiveBackendConfigured({ PROD: true, MODE: 'production', VITE_USE_MOCK: 'true' })).toBe(false);
    expect(isLiveBackendConfigured({ PROD: false, MODE: 'test' })).toBe(false);
  });
});
