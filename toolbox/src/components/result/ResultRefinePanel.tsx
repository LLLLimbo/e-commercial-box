import React, { useState } from 'react';
import {
  ChevronDown,
  ChevronRight,
  RefreshCw,
  RotateCcw,
  Wand2,
} from 'lucide-react';
import type { ProjectSection, SectionVersion } from '@/types/domain';
import type { RetentionState } from '@/utils/retention';

interface ResultRefinePanelProps {
  activeSection?: ProjectSection;
  activeVersion?: SectionVersion;
  retention: RetentionState;
  isActiveBusy: boolean;
  onRefine: (
    sectionId: string,
    mode: 'recompose' | 'repaint' | 'replay',
    instruction?: string,
  ) => Promise<void>;
}

export const ResultRefinePanel: React.FC<ResultRefinePanelProps> = ({
  activeSection,
  activeVersion,
  retention,
  isActiveBusy,
  onRefine,
}) => {
  const [repaintInstruction, setRepaintInstruction] = useState('');
  const [traceExpanded, setTraceExpanded] = useState(true);

  return (
    <aside
      style={{
        borderLeft: '1px solid var(--border-hairline)',
        background: 'var(--bg-surface)',
        padding: 14,
        overflowY: 'auto',
        display: 'flex',
        flexDirection: 'column',
        gap: 14,
      }}
    >
      {activeSection && (
        <div style={{ fontWeight: 600, fontSize: 13.5 }}>
          当前：第 {activeSection.orderIndex + 1} 张 ·{' '}
          {activeSection.imageRole === 'catalog_main'
            ? '商品卡主图'
            : activeSection.imageRole === 'catalog_aux'
              ? '商品卡附图'
              : '富文本详情图'}
        </div>
      )}

      {/* Read-only notice card when > 7 days */}
      {retention.isReadOnly && retention.readonlyBannerText && (
        <div
          data-testid="readonly-notice"
          className="elevated-card"
          style={{
            padding: 12,
            fontSize: 12,
            lineHeight: '18px',
            color: 'var(--text-secondary)',
            border: '1px solid var(--border-subtle)',
          }}
        >
          {retention.readonlyBannerText}
        </div>
      )}

      {activeSection && (
        <div style={{ display: 'flex', flexDirection: 'column', gap: 10, opacity: retention.isReadOnly ? 0.52 : 1 }}>
          {activeSection.imageRole === 'catalog_main' && (
            <div className="elevated-card" style={{ padding: 10, display: 'flex', flexDirection: 'column', gap: 6 }}>
              <button
                type="button"
                disabled={retention.isReadOnly || isActiveBusy}
                onClick={() => void onRefine(activeSection.id, 'recompose')}
                className="pill-btn"
                style={{
                  width: '100%',
                  padding: '8px 12px',
                  background: 'var(--brand-pill-bg)',
                  color: 'var(--brand-pill-text)',
                  fontWeight: 600,
                  display: 'inline-flex',
                  alignItems: 'center',
                  justifyContent: 'center',
                  gap: 6,
                }}
              >
                <RefreshCw size={14} className={isActiveBusy ? 'gemini-sparkle-spin' : undefined} />{' '}
                {activeSection.status === 'queued'
                  ? `排队中${activeSection.queuePosition ? ` · 第 ${activeSection.queuePosition} 位` : ''}`
                  : isActiveBusy
                    ? '正在精修生成...'
                    : '换构图重新生成 · 1额度'}
              </button>
              <div style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>
                保持商品外观与俄语文案，换全新角度与构图
              </div>
            </div>
          )}

          <div className="elevated-card" style={{ padding: 10, display: 'flex', flexDirection: 'column', gap: 8 }}>
            <div style={{ fontWeight: 600, fontSize: 12.5 }}>局部微调 / 按要求修改</div>
            <textarea
              rows={3}
              disabled={retention.isReadOnly || isActiveBusy}
              value={repaintInstruction}
              onChange={(e) => setRepaintInstruction(e.target.value)}
              placeholder="例如：把背景改为浅灰大理石，保留右侧主体"
              style={{
                width: '100%',
                padding: '7px 9px',
                borderRadius: 10,
                border: '1px solid var(--border-subtle)',
                background: 'var(--bg-surface)',
                resize: 'vertical',
              }}
            />
            <button
              type="button"
              disabled={retention.isReadOnly || isActiveBusy || !repaintInstruction.trim()}
              onClick={() => {
                const text = repaintInstruction;
                setRepaintInstruction('');
                void onRefine(activeSection.id, 'repaint', text);
              }}
              className="pill-btn"
              style={{
                width: '100%',
                padding: '7px 12px',
                background: 'var(--bg-surface)',
                border: '1px solid var(--border-subtle)',
                fontWeight: 600,
                display: 'inline-flex',
                alignItems: 'center',
                justifyContent: 'center',
                gap: 6,
              }}
            >
              <Wand2 size={14} /> 按要求修改 (消耗1额度)
            </button>
            <button
              type="button"
              disabled={retention.isReadOnly || isActiveBusy}
              onClick={() => void onRefine(activeSection.id, 'replay')}
              className="pill-btn"
              style={{
                width: '100%',
                padding: '7px 12px',
                background: 'var(--bg-surface)',
                border: '1px solid var(--border-subtle)',
                fontWeight: 500,
                display: 'inline-flex',
                alignItems: 'center',
                justifyContent: 'center',
                gap: 6,
              }}
            >
              <RotateCcw size={13} /> 按原方案重新生成 (1额度)
            </button>
          </div>
        </div>
      )}

      {/* Desensitized Traceability Panel (ZERO prompt) */}
      {activeSection && (
        <div style={{ borderTop: '1px solid var(--border-hairline)', paddingTop: 10 }}>
          <button
            type="button"
            onClick={() => setTraceExpanded((v) => !v)}
            style={{ width: '100%', display: 'flex', alignItems: 'center', justifyContent: 'space-between', fontWeight: 600, fontSize: 12.5 }}
          >
            <span>商品资料与溯源</span>
            {traceExpanded ? <ChevronDown size={14} /> : <ChevronRight size={14} />}
          </button>
          {traceExpanded && (
            <div className="tabular-nums" style={{ marginTop: 8, display: 'flex', flexDirection: 'column', gap: 5, fontSize: 12, color: 'var(--text-secondary)' }}>
              <div>
                尺寸：{activeVersion ? `${activeVersion.width}×${activeVersion.height}` : '900×1200'}{' '}
                ({activeVersion?.ratioValid !== false ? '3:4 正常' : '比例待人工核对'})
              </div>
              <div>售卖数量：{activeSection.saleQuantityNote}</div>
              <div>参考图：{activeSection.referenceFileNames.join(', ') || '主图锚点'}</div>
              <div style={{ display: 'flex', flexWrap: 'wrap', gap: 4, marginTop: 2 }}>
                {activeSection.factsTags.map((tag) => (
                  <span
                    key={tag}
                    style={{
                      fontSize: 11,
                      padding: '1px 7px',
                      borderRadius: 9999,
                      background: 'var(--bg-elevated)',
                      border: '1px solid var(--border-hairline)',
                    }}
                  >
                    {tag}
                  </span>
                ))}
              </div>
            </div>
          )}
        </div>
      )}
    </aside>
  );
};
