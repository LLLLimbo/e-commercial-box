import React from 'react';
import {
  AlertTriangle,
  Minus,
  Plus,
  RefreshCw,
  Sparkles,
} from 'lucide-react';
import type { ProjectRecord } from '@/types/domain';

const QUICK_VISUAL_TAGS = ['+ 纯静物不带人', '+ 木纹背景', '+ 冰雪冷峻风', '+ 极简现代', '+ 户外自然'];

interface CountStepperProps {
  title: string;
  subtitle: string;
  value: number;
  max: number;
  otherValue: number;
  decrementLabel: string;
  incrementLabel: string;
  onChange: (next: number) => void;
}

const CountStepper: React.FC<CountStepperProps> = ({
  title,
  subtitle,
  value,
  max,
  otherValue,
  decrementLabel,
  incrementLabel,
  onChange,
}) => (
  <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 12 }}>
    <div>
      <div style={{ fontWeight: 500, fontSize: 13 }}>{title}</div>
      <div style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>{subtitle}</div>
    </div>
    <div className="studio-stepper">
      <button
        type="button"
        aria-label={decrementLabel}
        disabled={value <= 0 || (value === 1 && otherValue === 0)}
        onClick={() => onChange(Math.max(0, value - 1))}
        className="studio-stepper-btn"
      >
        <Minus size={13} />
      </button>
      <span
        key={value}
        className="tabular-nums value-pop"
        style={{ width: 32, textAlign: 'center', fontWeight: 600, fontSize: 13.5 }}
      >
        {value}
      </span>
      <button
        type="button"
        aria-label={incrementLabel}
        disabled={value >= max}
        onClick={() => onChange(Math.min(max, value + 1))}
        className="studio-stepper-btn"
      >
        <Plus size={13} />
      </button>
    </div>
  </div>
);

interface AiSpecConfigPanelProps {
  project: ProjectRecord;
  analyzing: boolean;
  isZeroQuota: boolean;
  onChangeProject: (next: ProjectRecord) => void;
  onAnalyze: () => Promise<void>;
  onOpenRedeem: () => void;
}

export const AiSpecConfigPanel: React.FC<AiSpecConfigPanelProps> = ({
  project,
  analyzing,
  isZeroQuota,
  onChangeProject,
  onAnalyze,
  onOpenRedeem,
}) => {
  const reanalyzeRemaining = project.analysis
    ? Math.max(0, project.analysis.maxReanalyze - project.analysis.reanalyzeCount)
    : 3;

  const isTagSelected = (tag: string) => {
    const clean = tag.replace(/^\+\s*/, '');
    return project.userDirection.includes(clean);
  };

  const toggleQuickTag = (tag: string) => {
    const clean = tag.replace(/^\+\s*/, '');
    const tokens = project.userDirection
      .split(/[，,]/)
      .map((s) => s.trim())
      .filter(Boolean);
    if (tokens.includes(clean)) {
      const next = tokens.filter((t) => t !== clean).join('，');
      onChangeProject({ ...project, userDirection: next });
      return;
    }
    if (project.userDirection.includes(clean)) {
      const next = project.userDirection.replace(clean, '').replace(/^[，,\s]+|[，,\s]+$/g, '');
      onChangeProject({ ...project, userDirection: next });
      return;
    }
    const current = project.userDirection.trim();
    onChangeProject({
      ...project,
      userDirection: current ? `${current}，${clean}` : clean,
    });
  };

  return (
    <section
      className="surface-card"
      style={{ padding: 18, overflowY: 'auto', display: 'flex', flexDirection: 'column', gap: 14, minWidth: 0 }}
    >
      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 8, flexWrap: 'wrap', flexShrink: 0 }}>
        <h2 style={{ margin: 0, fontSize: 14.5, fontWeight: 600 }}>[2] 规格配置与 AI 识别</h2>
        <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
          {['Ozon 平台', 'Русский 俄语', '3:4 竖版', '标准画质'].map((badge) => (
            <span
              key={badge}
              style={{
                fontSize: 11,
                fontWeight: 500,
                padding: '3px 9px',
                borderRadius: 8,
                background: 'var(--bg-elevated)',
                border: '1px solid var(--border-hairline)',
                color: 'var(--text-secondary)',
              }}
            >
              {badge}
            </span>
          ))}
        </div>
      </div>

      {/* AI Product Recognition Card */}
      <div
        className={`ai-recognition-card ${analyzing ? 'is-analyzing' : ''}`}
        style={{
          padding: 14,
          display: 'flex',
          flexDirection: 'column',
          gap: 10,
        }}
      >
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 10 }}>
          <div style={{ display: 'flex', alignItems: 'center', gap: 7, fontWeight: 600, fontSize: 13.5 }}>
            <Sparkles
              size={16}
              className={analyzing ? 'gemini-sparkle-spin' : undefined}
              style={{ color: 'var(--brand-primary-hover)' }}
            />
            <span>商品智能识别</span>
          </div>
          <button
            type="button"
            disabled={analyzing || project.references.length === 0 || (project.analysis !== null && reanalyzeRemaining <= 0)}
            onClick={() => {
              if (isZeroQuota) {
                onOpenRedeem();
                return;
              }
              void onAnalyze();
            }}
            className="pill-btn tabular-nums"
            style={{
              padding: '5px 14px',
              background: 'var(--bg-glass)',
              border: '1px solid var(--border-subtle)',
              fontSize: 12,
              color: 'var(--text-primary)',
              fontWeight: 600,
              display: 'inline-flex',
              alignItems: 'center',
              gap: 6,
            }}
          >
            <RefreshCw size={12} className={analyzing ? 'gemini-sparkle-spin' : undefined} />
            <span>
              {analyzing
                ? '识别中...'
                : project.analysis
                  ? `重新识别 (剩余${reanalyzeRemaining}次免费)`
                  : '开始 AI 识别 (免费)'}
            </span>
          </button>
        </div>

        {analyzing ? (
          <div className="gemini-shimmer-box" style={{ height: 64, borderRadius: 10 }} />
        ) : project.analysis ? (
          <div className="gemini-fade-block" style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
            <div style={{ fontSize: 13, fontWeight: 600 }}>
              已识别：{project.analysis.productName}
              <span style={{ fontWeight: 400, fontSize: 12, color: 'var(--text-muted)', marginLeft: 8 }}>
                {project.analysis.category}
              </span>
            </div>
            <div style={{ fontSize: 12, color: 'var(--text-secondary)' }}>
              {project.analysis.visibleStructureSummary}
            </div>
            {project.analysis.sellingPoints && project.analysis.sellingPoints.length > 0 && (
              <div
                data-testid="analysis-selling-points"
                style={{
                  display: 'flex',
                  flexDirection: 'column',
                  gap: 4,
                  paddingTop: 6,
                  borderTop: '1px dashed var(--border-hairline)',
                }}
              >
                <div style={{ fontSize: 11.5, fontWeight: 600, color: 'var(--text-secondary)' }}>
                  提炼核心卖点（用于 7 图规划）
                </div>
                {project.analysis.sellingPoints.slice(0, 4).map((sp) => (
                  <div
                    key={sp.id}
                    style={{
                      display: 'flex',
                      alignItems: 'center',
                      gap: 6,
                      fontSize: 11.5,
                      color: 'var(--text-secondary)',
                    }}
                  >
                    <span
                      style={{
                        fontSize: 10,
                        fontWeight: 600,
                        padding: '1px 6px',
                        borderRadius: 9999,
                        background:
                          sp.priority === 'high' ? 'var(--brand-pill-bg)' : 'var(--bg-surface)',
                        color:
                          sp.priority === 'high' ? 'var(--brand-pill-text)' : 'var(--text-muted)',
                        border: '1px solid var(--border-hairline)',
                        flexShrink: 0,
                      }}
                    >
                      {sp.priority === 'high' ? '主推' : sp.priority === 'medium' ? '常规' : '补充'}
                    </span>
                    <span style={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                      {sp.benefit}
                    </span>
                  </div>
                ))}
              </div>
            )}
            {project.analysis.uncertainties.map((warn, i) => (
              <div
                key={i}
                style={{
                  fontSize: 12,
                  color: 'var(--semantic-warning)',
                  background: 'var(--semantic-warning-bg)',
                  padding: '5px 9px',
                  borderRadius: 8,
                  display: 'flex',
                  alignItems: 'center',
                  gap: 5,
                }}
              >
                <AlertTriangle size={13} /> <span>{warn}</span>
              </div>
            ))}
          </div>
        ) : (
          <div style={{ fontSize: 12, color: 'var(--text-secondary)' }}>
            上传商品图片后可免费识别主体结构与事实摘要（需账户可用额度 ≥ 1 张防刷门禁）。
          </div>
        )}
      </div>

      {/* Count Configuration */}
      <div style={{ borderTop: '1px solid var(--border-hairline)', paddingTop: 12, display: 'flex', flexDirection: 'column', gap: 12, flexShrink: 0 }}>
        <div style={{ fontWeight: 600, fontSize: 13 }}>生成张数配置（标准画质 3:4 · 1 张 = 1 额度）</div>

        <CountStepper
          title="商品卡图片（主图 + 附图）"
          subtitle="第 1 张为 Ozon 搜索主图，支持 0–10 张"
          value={project.heroCount}
          max={10}
          otherValue={project.detailCount}
          decrementLabel="减少商品卡张数"
          incrementLabel="增加商品卡张数"
          onChange={(heroCount) => onChangeProject({ ...project, heroCount })}
        />

        <CountStepper
          title="富文本详情图"
          subtitle="深入拆解参数与使用场景，支持 0–20 张"
          value={project.detailCount}
          max={20}
          otherValue={project.heroCount}
          decrementLabel="减少详情图张数"
          incrementLabel="增加详情图张数"
          onChange={(detailCount) => onChangeProject({ ...project, detailCount })}
        />
      </div>

      {/* Custom Visual Direction + Quick Tags */}
      <div style={{ borderTop: '1px solid var(--border-hairline)', paddingTop: 12, display: 'flex', flexDirection: 'column', gap: 9, flexShrink: 0 }}>
        <div style={{ fontWeight: 600, fontSize: 13 }}>自定义视觉要求（可选）</div>
        <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
          {QUICK_VISUAL_TAGS.map((tag) => {
            const active = isTagSelected(tag);
            return (
              <button
                key={tag}
                type="button"
                onClick={() => toggleQuickTag(tag)}
                className="pill-btn"
                style={{
                  padding: '4px 11px',
                  fontSize: 11.5,
                  fontWeight: active ? 600 : 400,
                  background: active ? 'var(--brand-pill-bg)' : 'var(--bg-elevated)',
                  border: `1px solid ${active ? 'var(--brand-pill-border)' : 'var(--border-hairline)'}`,
                  color: active ? 'var(--brand-pill-text)' : 'var(--text-secondary)',
                }}
              >
                {tag}
              </button>
            );
          })}
        </div>
        <textarea
          rows={3}
          maxLength={1200}
          value={project.userDirection}
          onChange={(e) => onChangeProject({ ...project, userDirection: e.target.value })}
          placeholder="输入配色、背景风格或灯光效果（如：浅色背景、现代厨房背景、突出金属光泽）..."
          className="studio-input"
          style={{ padding: '9px 12px', resize: 'vertical' }}
        />
      </div>

      {/* Smooth Advanced Mode Toggle */}
      <div
        className="elevated-card"
        style={{
          padding: 13,
          display: 'flex',
          flexDirection: 'column',
          gap: 6,
          marginTop: 'auto',
          flexShrink: 0,
        }}
      >
        <label style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 12, cursor: 'pointer' }}>
          <div>
            <div style={{ fontWeight: 600, fontSize: 13 }}>高级模式（生图前核对俄语文案）</div>
            <div style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>
              关闭时默认一键自动直出；开启后可在生图前人工微调每张图俄语文案
            </div>
          </div>
          <span className={`studio-switch ${project.advancedMode ? 'is-checked' : ''}`}>
            <input
              type="checkbox"
              checked={project.advancedMode}
              onChange={(e) => onChangeProject({ ...project, advancedMode: e.target.checked })}
              className="studio-switch-input"
            />
            <span className="studio-switch-thumb" />
          </span>
        </label>
      </div>
    </section>
  );
};
