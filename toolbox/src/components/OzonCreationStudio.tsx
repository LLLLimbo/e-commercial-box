import React from 'react';
import { Gem, Sparkles } from 'lucide-react';
import type { ProjectRecord, QuotaSummary } from '@/types/domain';
import { ProductMaterialsPanel } from './studio/ProductMaterialsPanel';
import { AiSpecConfigPanel } from './studio/AiSpecConfigPanel';

interface OzonCreationStudioProps {
  project: ProjectRecord;
  quota: QuotaSummary;
  analyzing: boolean;
  startingRun: boolean;
  onChangeProject: (next: ProjectRecord) => void;
  onAnalyze: () => Promise<void>;
  onStartRun: () => Promise<void>;
  onOpenRedeem: () => void;
}

export const OzonCreationStudio: React.FC<OzonCreationStudioProps> = ({
  project,
  quota,
  analyzing,
  startingRun,
  onChangeProject,
  onAnalyze,
  onStartRun,
  onOpenRedeem,
}) => {
  const totalOutputCount = project.heroCount + project.detailCount;
  const isZeroQuota = quota.availableQuota <= 0;
  const isInsufficient = !isZeroQuota && quota.availableQuota < totalOutputCount;

  const handlePrimaryAction = () => {
    if (isZeroQuota || isInsufficient) {
      onOpenRedeem();
      return;
    }
    void onStartRun();
  };

  return (
    <div style={{ display: 'flex', flexDirection: 'column', height: '100%', overflow: 'hidden' }}>
      {/* Two-Column Creation Body (48% Left / 52% Right) */}
      <div
        style={{
          flex: 1,
          minHeight: 0,
          display: 'grid',
          gridTemplateColumns: 'minmax(0, 48fr) minmax(0, 52fr)',
          gap: 16,
          padding: 16,
          overflow: 'hidden',
        }}
      >
        <ProductMaterialsPanel project={project} onChangeProject={onChangeProject} />
        <AiSpecConfigPanel
          project={project}
          analyzing={analyzing}
          isZeroQuota={isZeroQuota}
          onChangeProject={onChangeProject}
          onAnalyze={onAnalyze}
          onOpenRedeem={onOpenRedeem}
        />
      </div>

      {/* Sticky Bottom Budget Bar */}
      <footer
        data-testid="budget-bar"
        style={{
          padding: '11px 20px',
          background: isZeroQuota || isInsufficient ? 'var(--semantic-warning-bg)' : 'var(--bg-window)',
          borderTop: '1px solid var(--border-hairline)',
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'space-between',
          gap: 16,
          transition: 'background-color 200ms var(--ease-gemini)',
        }}
      >
        <div style={{ display: 'flex', alignItems: 'center', gap: 8, fontSize: 12.5 }}>
          {isZeroQuota ? (
            <button
              type="button"
              onClick={onOpenRedeem}
              style={{
                color: 'var(--semantic-warning)',
                fontWeight: 600,
                display: 'inline-flex',
                alignItems: 'center',
                gap: 6,
              }}
            >
              <Gem size={15} />
              <span>当前可用额度为 0，请先输入兑换码激活额度（点击立即兑换，已填资料不会丢失）</span>
            </button>
          ) : isInsufficient ? (
            <span className="tabular-nums" style={{ color: 'var(--semantic-warning)', fontWeight: 600 }}>
              当前可用额度 {quota.availableQuota} 张，不足本次预计消耗 {totalOutputCount} 张，请先兑换激活或调低张数
            </span>
          ) : (
            <span className="tabular-nums" style={{ color: 'var(--text-secondary)' }}>
              预计消耗：<strong style={{ color: 'var(--text-primary)' }}>{totalOutputCount} 张额度</strong>
              （当前可用 {quota.availableQuota} 张 · 永久有效）· 仅落盘成功扣费
            </span>
          )}
        </div>

        <button
          type="button"
          disabled={startingRun || project.references.length === 0 || totalOutputCount < 1}
          onClick={handlePrimaryAction}
          className="gemini-btn-ai tabular-nums"
          style={{ padding: '9px 22px', borderRadius: 10, display: 'inline-flex', alignItems: 'center', gap: 7 }}
        >
          <Sparkles size={15} />
          <span>
            {isZeroQuota || isInsufficient
              ? '输入兑换码激活额度'
              : startingRun
                ? '正在提交任务...'
                : project.advancedMode
                  ? `生成俄语文案方案（下一步 · ${totalOutputCount}张）`
                  : `一键生成 ${totalOutputCount} 张图片`}
          </span>
        </button>
      </footer>
    </div>
  );
};
