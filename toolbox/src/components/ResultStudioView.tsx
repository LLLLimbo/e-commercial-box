import React, { useEffect, useRef, useState } from 'react';
import {
  AlertCircle,
  AlertTriangle,
  ArrowLeft,
  ChevronDown,
  Clock,
  Columns2,
  Download,
  Maximize2,
  Minimize2,
  Sparkles,
} from 'lucide-react';
import type { ProjectRecord, ProjectSection } from '@/types/domain';
import { getDefaultExportDir, tauriBridge } from '@/services/tauriBridge';
import { evaluateRetention } from '@/utils/retention';
import { ResultFilmstrip } from './result/ResultFilmstrip';
import { ResultRefinePanel } from './result/ResultRefinePanel';

interface ResultStudioViewProps {
  project: ProjectRecord;
  onBackToLibrary: () => void;
  onCloneNewSet: (project: ProjectRecord) => void;
  onRegenerateSection: (
    projectId: string,
    sectionId: string,
    mode: 'recompose' | 'repaint' | 'replay',
    instruction?: string,
  ) => Promise<void>;
  onActivateVersion: (projectId: string, sectionId: string, assetId: string) => Promise<void>;
  onSimulateSlotFailure?: (projectId: string, sectionId: string) => Promise<void>;
}

export const ResultStudioView: React.FC<ResultStudioViewProps> = ({
  project,
  onBackToLibrary,
  onCloneNewSet,
  onRegenerateSection,
  onActivateVersion,
}) => {
  const [selectedId, setSelectedId] = useState<string>(project.sections[0]?.id ?? '');
  const [zoom, setZoom] = useState<'fit' | '75' | '100'>('fit');
  const [fullscreen, setFullscreen] = useState(false);
  const [compareOrigin, setCompareOrigin] = useState(false);
  const [exportMenuOpen, setExportMenuOpen] = useState(false);
  const [exportToast, setExportToast] = useState<string | null>(null);
  const [submittingIds, setSubmittingIds] = useState<Record<string, boolean>>({});
  const exportMenuRef = useRef<HTMLDivElement | null>(null);

  const retention = evaluateRetention(project.expiresAt, project.isCachedLocally);
  const sections = project.sections;
  const activeSection: ProjectSection | undefined =
    sections.find((s) => s.id === selectedId) ?? sections[0];
  const isActiveBusy = Boolean(
    activeSection &&
      (activeSection.status === 'queued' ||
        activeSection.status === 'generating' ||
        submittingIds[activeSection.id]),
  );

  const activeVersion =
    activeSection?.versions.find((v) => v.assetId === activeSection.currentAssetId) ??
    activeSection?.versions.at(-1);

  const mainSourceUrl =
    project.references.find((r) => r.isMainAnchor)?.previewUrl ?? project.references[0]?.previewUrl;

  const heroSections = sections.filter((s) => s.kind === 'HERO');
  const detailSections = sections.filter((s) => s.kind === 'DETAIL');

  useEffect(() => {
    if (!exportMenuOpen) return;
    const handleClickOutside = (e: MouseEvent) => {
      if (exportMenuRef.current && !exportMenuRef.current.contains(e.target as Node)) {
        setExportMenuOpen(false);
      }
    };
    window.addEventListener('mousedown', handleClickOutside);
    return () => window.removeEventListener('mousedown', handleClickOutside);
  }, [exportMenuOpen]);

  // Keyboard shortcuts: <- / ->, Space, Ctrl+E / Cmd+E, Esc
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      const target = e.target as HTMLElement | null;
      const inInput = target && (target.tagName === 'INPUT' || target.tagName === 'TEXTAREA' || target.tagName === 'SELECT');

      if (e.key === 'Escape') {
        setFullscreen(false);
        setExportMenuOpen(false);
        return;
      }
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'e') {
        e.preventDefault();
        setExportMenuOpen((v) => !v);
        return;
      }
      if (inInput) return;

      if (e.key === ' ') {
        e.preventDefault();
        setFullscreen((v) => !v);
        return;
      }
      if (e.key === 'ArrowLeft' || e.key === 'ArrowRight') {
        const idx = sections.findIndex((s) => s.id === activeSection?.id);
        if (idx < 0) return;
        const nextIdx = e.key === 'ArrowLeft' ? Math.max(0, idx - 1) : Math.min(sections.length - 1, idx + 1);
        setSelectedId(sections[nextIdx].id);
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [sections, activeSection?.id]);

  const runRefine = async (
    sectionId: string,
    mode: 'recompose' | 'repaint' | 'replay',
    instruction?: string,
  ) => {
    setSubmittingIds((prev) => ({ ...prev, [sectionId]: true }));
    try {
      await onRegenerateSection(project.id, sectionId, mode, instruction);
    } finally {
      setSubmittingIds((prev) => {
        const next = { ...prev };
        delete next[sectionId];
        return next;
      });
    }
  };

  const handleExport = async (format: 'folder' | 'zip') => {
    setExportMenuOpen(false);
    const exportDir =
      (await tauriBridge.getLocalSetting('default_export_dir', project.userId)) ||
      getDefaultExportDir();
    const items = sections
      .map((s) => {
        const v = s.versions.find((ver) => ver.assetId === s.currentAssetId) ?? s.versions.at(-1);
        if (!v) return null;
        return {
          assetId: v.assetId,
          orderIndex: s.orderIndex,
          kind: s.kind,
          imageRole: s.imageRole,
          title: s.title,
          fileName: `${String(s.orderIndex + 1).padStart(2, '0')}-${s.imageRole}.png`,
          width: v.width,
          height: v.height,
          ratioValid: v.ratioValid,
          presignedUrl: v.imageUrl,
          mimeType: 'image/png',
        };
      })
      .filter((x): x is NonNullable<typeof x> => x !== null);

    const res = await tauriBridge.exportProjectImages({
      userId: project.userId,
      projectId: project.id,
      projectName: project.name,
      targetPath: exportDir,
      format,
      cloudExpiresAt: Math.floor(new Date(project.expiresAt).getTime() / 1000),
      productInfo: {
        title: project.ozonProduct.title || project.name,
        specifications: project.ozonProduct.specifications,
        saleQuantity: project.ozonProduct.saleQuantity,
      },
      items,
    });
    setExportToast(`已导出 ${res.exportedCount} 张图片至 ${res.outputPath}（已归档 00-商品卡 / 01-详情图，无任何 Prompt）`);
    window.setTimeout(() => setExportToast(null), 5000);
  };

  return (
    <div style={{ display: 'flex', flexDirection: 'column', height: '100%', overflow: 'hidden' }}>
      {/* Top Action & Retention Header */}
      <div
        style={{
          padding: '10px 16px',
          background: 'var(--bg-sidebar)',
          borderBottom: '1px solid var(--border-hairline)',
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'space-between',
          gap: 12,
        }}
      >
        <div style={{ display: 'flex', alignItems: 'center', gap: 10, minWidth: 0 }}>
          <button
            type="button"
            onClick={onBackToLibrary}
            className="pill-btn"
            style={{ padding: '5px 10px', display: 'inline-flex', alignItems: 'center', gap: 5, fontSize: 12.5, color: 'var(--text-secondary)' }}
          >
            <ArrowLeft size={14} /> 返回作品库
          </button>
          <span style={{ fontWeight: 600, fontSize: 14.5, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
            {project.name}
          </span>
          <span
            data-testid="retention-badge"
            className="tabular-nums"
            style={{
              fontSize: 11.5,
              fontWeight: 600,
              padding: '3px 10px',
              borderRadius: 9999,
              background:
                retention.tier === 'safe'
                  ? 'var(--semantic-success-bg)'
                  : retention.tier === 'warning'
                    ? 'var(--semantic-warning-bg)'
                    : 'var(--bg-elevated)',
              color:
                retention.tier === 'safe'
                  ? 'var(--semantic-success)'
                  : retention.tier === 'warning'
                    ? 'var(--semantic-warning)'
                    : 'var(--text-secondary)',
              border: '1px solid var(--border-hairline)',
              flexShrink: 0,
            }}
          >
            {retention.badgeText}
          </span>
        </div>

        <div ref={exportMenuRef} style={{ display: 'flex', alignItems: 'center', gap: 8, position: 'relative', flexShrink: 0 }}>
          <button
            type="button"
            disabled={retention.isReadOnly}
            onClick={() => onCloneNewSet(project)}
            className="studio-btn-secondary"
            title={retention.isReadOnly ? '作品已超 7 天只读，请新建创作' : '复用素材再生成一套'}
            style={{
              padding: '6px 13px',
              fontSize: 12.5,
            }}
          >
            再生成一套
          </button>

          <button
            type="button"
            disabled={retention.tier === 'expired_uncached'}
            onClick={() => setExportMenuOpen((v) => !v)}
            className="studio-btn-primary"
            style={{
              padding: '6px 14px',
              borderRadius: 9999,
              fontSize: 12.5,
              display: 'inline-flex',
              alignItems: 'center',
              gap: 6,
            }}
          >
            <Download size={14} />
            <span>导出全部</span>
            <ChevronDown size={13} className={`chevron-rotate ${exportMenuOpen ? 'is-open' : ''}`} />
          </button>

          {exportMenuOpen && (
            <div
              className="surface-card dropdown-menu"
              style={{
                position: 'absolute',
                right: 0,
                top: 38,
                width: 220,
                padding: 6,
                zIndex: 45,
                boxShadow: 'var(--shadow-modal)',
              }}
            >
              <button
                type="button"
                onClick={() => void handleExport('folder')}
                className="pill-btn"
                style={{ width: '100%', padding: '8px 10px', textAlign: 'left', fontSize: 12.5 }}
              >
                导出到指定文件夹
              </button>
              <button
                type="button"
                onClick={() => void handleExport('zip')}
                className="pill-btn"
                style={{ width: '100%', padding: '8px 10px', textAlign: 'left', fontSize: 12.5 }}
              >
                导出为 ZIP 压缩包
              </button>
            </div>
          )}
        </div>
      </div>

      {/* Tier 2 Warning Bar (<=48h) */}
      {retention.tier === 'warning' && (
        <div
          className="banner-strip"
          style={{
            padding: '7px 16px',
            background: 'var(--semantic-warning-bg)',
            color: 'var(--semantic-warning)',
            fontSize: 12.5,
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'space-between',
          }}
        >
          <span style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
            <AlertTriangle size={14} />
            <span>云端原图与成图即将到期（剩余 {retention.remainingHours} 小时），请及时导出本地备份。</span>
          </span>
          <button
            type="button"
            onClick={() => void handleExport('folder')}
            className="pill-btn"
            style={{
              padding: '3px 12px',
              background: 'var(--bg-surface)',
              color: 'var(--semantic-warning)',
              fontWeight: 600,
              fontSize: 12,
            }}
          >
            立即导出到本地
          </button>
        </div>
      )}

      {exportToast && (
        <div
          className="banner-strip"
          style={{
            padding: '7px 16px',
            background: 'var(--semantic-success-bg)',
            color: 'var(--semantic-success)',
            fontSize: 12,
          }}
        >
          {exportToast}
        </div>
      )}

      {project.runStatus === 'PENDING' && (
        <div
          data-testid="project-queue-banner"
          className="tabular-nums banner-strip"
          style={{
            padding: '7px 16px',
            background: 'var(--brand-pill-bg)',
            color: 'var(--brand-pill-text)',
            fontSize: 12,
            fontWeight: 500,
            display: 'flex',
            alignItems: 'center',
            gap: 6,
          }}
        >
          <Clock size={14} />
          <span>
            {project.queuePosition && project.queuePosition > 0
              ? `任务已进入队列 · 当前排第 ${project.queuePosition} 位，按先进先出依序处理`
              : '任务已进入队列，等待空闲通道处理...'}
          </span>
        </div>
      )}

      {/* 3-Column Studio Body */}
      <div
        style={{
          flex: 1,
          minHeight: 0,
          display: 'grid',
          gridTemplateColumns: '176px minmax(0, 1fr) 320px',
          overflow: 'hidden',
        }}
      >
        <ResultFilmstrip
          heroSections={heroSections}
          detailSections={detailSections}
          activeSectionId={activeSection?.id}
          onSelectSection={setSelectedId}
        />

        {/* Center Fluid: 3:4 High-Res Canvas */}
        <main
          className="canvas-stage"
          style={{
            display: 'flex',
            flexDirection: 'column',
            alignItems: 'center',
            justifyContent: 'space-between',
            padding: 16,
            overflow: 'hidden',
            position: fullscreen ? 'fixed' : 'relative',
            inset: fullscreen ? 0 : undefined,
            zIndex: fullscreen ? 75 : undefined,
          }}
        >
          <div style={{ flex: 1, minHeight: 0, width: '100%', display: 'flex', overflow: zoom === 'fit' ? 'hidden' : 'auto' }}>
            {retention.tier === 'expired_uncached' ? (
              <div className="surface-card modal-panel" style={{ maxWidth: 420, padding: 28, textAlign: 'center', margin: 'auto' }}>
                <AlertCircle size={28} style={{ color: 'var(--text-muted)', marginBottom: 8 }} />
                <div style={{ fontWeight: 600, fontSize: 14, marginBottom: 6 }}>无法加载作品图片</div>
                <div style={{ fontSize: 12.5, color: 'var(--text-secondary)', lineHeight: '20px' }}>
                  该作品云端原图与成图已超过 7 天清理期，且本机无本地缓存，无法再次下载。
                </div>
              </div>
            ) : activeSection?.status === 'queued' ? (
              <div
                className="surface-card"
                data-testid="canvas-queued"
                style={{
                  margin: 'auto',
                  maxWidth: '100%',
                  maxHeight: '100%',
                  height: 'min(540px, 72vh)',
                  aspectRatio: '3 / 4',
                  borderRadius: 16,
                  border: '1px solid var(--border-hairline)',
                  display: 'flex',
                  flexDirection: 'column',
                  alignItems: 'center',
                  justifyContent: 'center',
                  gap: 10,
                  padding: 24,
                  textAlign: 'center',
                }}
              >
                <div
                  style={{
                    width: 48,
                    height: 48,
                    borderRadius: 9999,
                    background: 'var(--brand-pill-bg)',
                    color: 'var(--brand-pill-text)',
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'center',
                  }}
                >
                  <Clock size={22} />
                </div>
                <div className="tabular-nums" style={{ fontWeight: 600, fontSize: 14 }}>
                  {activeSection.queuePosition && activeSection.queuePosition > 0
                    ? `任务排队中 · 当前第 ${activeSection.queuePosition} 位`
                    : '任务排队中，即将开始绘制...'}
                </div>
                <div style={{ fontSize: 12, color: 'var(--text-muted)', lineHeight: '19px' }}>
                  可自由切换查看或提交其他图片精修，无需阻塞等待
                </div>
              </div>
            ) : activeSection?.status === 'generating' ? (
              <div
                className="gemini-shimmer-box"
                data-testid="canvas-shimmer"
                style={{
                  margin: 'auto',
                  maxWidth: '100%',
                  maxHeight: '100%',
                  height: 'min(540px, 72vh)',
                  aspectRatio: '3 / 4',
                  borderRadius: 16,
                  border: '1px solid var(--border-hairline)',
                  display: 'flex',
                  flexDirection: 'column',
                  alignItems: 'center',
                  justifyContent: 'center',
                  gap: 10,
                }}
              >
                <Sparkles size={28} className="gemini-sparkle-spin" style={{ color: 'var(--brand-primary)' }} />
                <div style={{ fontWeight: 600, fontSize: 13 }}>AI 正在绘制 3:4 俄语成品图...</div>
                <div style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>仅成功落盘后扣费 · 完成后自动本地缓存</div>
              </div>
            ) : activeSection?.status === 'failed' ? (
              <div
                className="surface-card modal-panel"
                data-testid="canvas-failed"
                style={{ margin: 'auto', maxWidth: 400, padding: 24, textAlign: 'center', display: 'flex', flexDirection: 'column', gap: 10, alignItems: 'center' }}
              >
                <AlertCircle size={28} style={{ color: 'var(--semantic-danger)' }} />
                <div style={{ fontWeight: 600, fontSize: 14 }}>第 {activeSection.orderIndex + 1} 张生成失败</div>
                <div style={{ fontSize: 12.5, color: 'var(--text-secondary)' }}>
                  {activeSection.failureReason || '上游通道暂时无响应'}
                </div>
                <div
                  style={{
                    padding: '4px 12px',
                    borderRadius: 9999,
                    background: 'var(--semantic-success-bg)',
                    color: 'var(--semantic-success)',
                    fontWeight: 600,
                    fontSize: 12,
                  }}
                >
                  本张未扣除您的额度
                </div>
                {!retention.isReadOnly && (
                  <button
                    type="button"
                    disabled={isActiveBusy}
                    onClick={() => void runRefine(activeSection.id, 'replay')}
                    className="gemini-btn-ai"
                    style={{ padding: '7px 18px', marginTop: 4 }}
                  >
                    {isActiveBusy ? '任务处理中...' : '重试生成（1额度）'}
                  </button>
                )}
              </div>
            ) : activeVersion ? (
              <div
                style={{
                  margin: 'auto',
                  display: 'flex',
                  alignItems: 'center',
                  justifyContent: 'center',
                  gap: 16,
                  width: zoom === 'fit' ? '100%' : 'max-content',
                  height: zoom === 'fit' ? '100%' : 'auto',
                  minHeight: 0,
                }}
              >
                {compareOrigin && mainSourceUrl && (
                  <div
                    className="gemini-fade-block"
                    style={{
                      display: 'flex',
                      flexDirection: 'column',
                      alignItems: 'center',
                      justifyContent: 'center',
                      gap: 6,
                      flex: zoom === 'fit' ? '1 1 0' : '0 0 auto',
                      minWidth: 0,
                      height: zoom === 'fit' ? '100%' : 'auto',
                    }}
                  >
                    <span style={{ fontSize: 11.5, color: 'var(--text-muted)', whiteSpace: 'nowrap' }}>原始商品主图</span>
                    <img
                      src={mainSourceUrl}
                      alt="商品原图"
                      style={
                        zoom === 'fit'
                          ? {
                              maxWidth: '100%',
                              maxHeight: 'min(500px, calc(100% - 26px))',
                              width: 'auto',
                              height: 'auto',
                              aspectRatio: '3 / 4',
                              objectFit: 'contain',
                              borderRadius: 14,
                              background: '#fff',
                              boxShadow: 'var(--shadow-soft)',
                            }
                          : {
                              height: zoom === '100' ? 620 : 460,
                              aspectRatio: '3 / 4',
                              objectFit: 'contain',
                              borderRadius: 14,
                              background: '#fff',
                              boxShadow: 'var(--shadow-soft)',
                            }
                      }
                    />
                  </div>
                )}
                <div
                  style={{
                    display: 'flex',
                    flexDirection: 'column',
                    alignItems: 'center',
                    justifyContent: 'center',
                    gap: 6,
                    flex: zoom === 'fit' ? (compareOrigin && mainSourceUrl ? '1 1 0' : '0 1 auto') : '0 0 auto',
                    minWidth: 0,
                    maxWidth: '100%',
                    height: zoom === 'fit' ? '100%' : 'auto',
                  }}
                >
                  {compareOrigin && (
                    <span style={{ fontSize: 11.5, color: 'var(--brand-primary-hover)', fontWeight: 600, whiteSpace: 'nowrap' }}>
                      当前成品图
                    </span>
                  )}
                  <img
                    key={activeVersion.assetId}
                    src={activeVersion.imageUrl}
                    alt={activeSection?.title || 'Ozon 成品图'}
                    className="gemini-image-enter"
                    style={
                      zoom === 'fit'
                        ? {
                            maxWidth: '100%',
                            maxHeight: compareOrigin && mainSourceUrl ? 'min(500px, calc(100% - 26px))' : 'min(540px, 100%)',
                            width: 'auto',
                            height: 'auto',
                            aspectRatio: '3 / 4',
                            objectFit: 'contain',
                            borderRadius: 14,
                            background: '#fff',
                            boxShadow: 'var(--shadow-modal)',
                          }
                        : {
                            height: zoom === '100' ? 620 : 460,
                            aspectRatio: '3 / 4',
                            objectFit: 'contain',
                            borderRadius: 14,
                            background: '#fff',
                            boxShadow: 'var(--shadow-modal)',
                          }
                    }
                  />
                </div>
              </div>
            ) : null}
          </div>

          {/* Canvas Bottom Floating Glass Toolbar */}
          <div className="canvas-toolbar" style={{ marginTop: 10 }}>
            <select
              aria-label="画布缩放"
              value={zoom}
              onChange={(e) => setZoom(e.target.value as 'fit' | '75' | '100')}
              style={{ border: 'none', background: 'transparent', fontWeight: 500, cursor: 'pointer', outline: 'none', padding: '2px 4px', whiteSpace: 'nowrap', flexShrink: 0 }}
            >
              <option value="fit">自适应</option>
              <option value="75">75%</option>
              <option value="100">100%</option>
            </select>

            <span className="toolbar-divider" style={{ flexShrink: 0 }} />

            <button
              type="button"
              onClick={() => setFullscreen((v) => !v)}
              className="pill-btn"
              style={{ padding: '4px 9px', display: 'inline-flex', alignItems: 'center', gap: 4, whiteSpace: 'nowrap', flexShrink: 0 }}
            >
              {fullscreen ? <Minimize2 size={13} /> : <Maximize2 size={13} />}
              <span>{fullscreen ? '退出全屏 (Esc)' : '全屏 (Space)'}</span>
            </button>

            <span className="toolbar-divider" style={{ flexShrink: 0 }} />

            <button
              type="button"
              onClick={() => setCompareOrigin((v) => !v)}
              className="pill-btn"
              style={{
                padding: '4px 9px',
                display: 'inline-flex',
                alignItems: 'center',
                gap: 4,
                whiteSpace: 'nowrap',
                flexShrink: 0,
                background: compareOrigin ? 'var(--brand-pill-bg)' : 'transparent',
                color: compareOrigin ? 'var(--brand-pill-text)' : 'var(--text-primary)',
              }}
            >
              <Columns2 size={13} />
              <span>对比原图</span>
            </button>

            {activeSection && activeSection.versions.length > 0 && (
              <>
                <span className="toolbar-divider" style={{ flexShrink: 0 }} />
                <select
                  aria-label="切换版本"
                  value={activeVersion?.assetId || ''}
                  onChange={(e) => void onActivateVersion(project.id, activeSection.id, e.target.value)}
                  className="tabular-nums"
                  style={{ border: 'none', background: 'transparent', fontWeight: 500, cursor: 'pointer', outline: 'none', padding: '2px 4px', whiteSpace: 'nowrap', flexShrink: 0 }}
                >
                  {activeSection.versions.map((v) => (
                    <option key={v.assetId} value={v.assetId}>
                      版本 v{v.versionNumber} {v.assetId === activeSection.currentAssetId ? '(当前)' : ''}
                    </option>
                  ))}
                </select>
              </>
            )}
          </div>
        </main>

        <ResultRefinePanel
          activeSection={activeSection}
          activeVersion={activeVersion}
          retention={retention}
          isActiveBusy={isActiveBusy}
          onRefine={runRefine}
        />
      </div>
    </div>
  );
};
