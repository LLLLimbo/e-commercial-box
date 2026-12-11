import React, { useState } from 'react';
import {
  ChevronDown,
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
        background: 'var(--bg-sidebar)',
        padding: 16,
        overflowY: 'auto',
        display: 'flex',
        flexDirection: 'column',
        gap: 14,
      }}
    >
      {activeSection && (
        <div style={{ fontWeight: 600, fontSize: 14, color: 'var(--text-primary)' }}>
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
          className="readonly-amber-card gemini-fade-block"
        >
          {retention.readonlyBannerText}
        </div>
      )}

      {activeSection && (
        <div style={{ display: 'flex', flexDirection: 'column', gap: 12, opacity: retention.isReadOnly ? 0.56 : 1 }}>
          {activeSection.imageRole === 'catalog_main' && (
            <div className="elevated-card" style={{ padding: 12, display: 'flex', flexDirection: 'column', gap: 7 }}>
              <button
                type="button"
                disabled={retention.isReadOnly || isActiveBusy}
                onClick={() => void onRefine(activeSection.id, 'recompose')}
                className="studio-btn-secondary"
                style={{
                  width: '100%',
                  padding: '9px 12px',
                  fontWeight: 600,
                  fontSize: 12.5,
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

          <div className="elevated-card" style={{ padding: 12, display: 'flex', flexDirection: 'column', gap: 9 }}>
            <div style={{ fontWeight: 600, fontSize: 12.5 }}>局部微调 / 按要求修改</div>
            <textarea
              rows={3}
              disabled={retention.isReadOnly || isActiveBusy}
              value={repaintInstruction}
              onChange={(e) => setRepaintInstruction(e.target.value)}
              placeholder="例如：把背景改为浅灰大理石，突出右侧主体"
              className="studio-input"
              style={{
                padding: '8px 10px',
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
              className="studio-btn-secondary"
              style={{
                width: '100%',
                padding: '8px 12px',
                fontWeight: 600,
                fontSize: 12.5,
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
              className="studio-btn-secondary"
              style={{
                width: '100%',
                padding: '8px 12px',
                fontWeight: 500,
                fontSize: 12.5,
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
        <div style={{ borderTop: '1px solid var(--border-hairline)', paddingTop: 12 }}>
          <button
            type="button"
            onClick={() => setTraceExpanded((v) => !v)}
            style={{ width: '100%', display: 'flex', alignItems: 'center', justifyContent: 'space-between', fontWeight: 600, fontSize: 12.5 }}
          >
            <span>商品资料与溯源</span>
            <ChevronDown size={14} className={`chevron-rotate ${traceExpanded ? 'is-open' : ''}`} style={{ color: 'var(--text-muted)' }} />
          </button>
          {traceExpanded && (
            <div className="tabular-nums gemini-fade-block" style={{ marginTop: 9, display: 'flex', flexDirection: 'column', gap: 6, fontSize: 12, color: 'var(--text-secondary)' }}>
              <div>
                尺寸：{activeVersion ? `${activeVersion.width}×${activeVersion.height}` : '900×1200'}{' '}
                ({activeVersion?.ratioValid !== false ? '3:4 正常' : '比例待人工核对'})
              </div>
              <div>售卖数量：{activeSection.saleQuantityNote}</div>
              <div>参考图：{activeSection.referenceFileNames.join(', ') || '主图锚点'}</div>
              <div style={{ display: 'flex', flexWrap: 'wrap', gap: 5, marginTop: 3 }}>
                {activeSection.factsTags.map((tag) => (
                  <span
                    key={tag}
                    style={{
                      fontSize: 11,
                      padding: '2px 8px',
                      borderRadius: 6,
                      background: 'var(--bg-elevated)',
                      border: '1px solid var(--border-hairline)',
                      color: 'var(--text-secondary)',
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
