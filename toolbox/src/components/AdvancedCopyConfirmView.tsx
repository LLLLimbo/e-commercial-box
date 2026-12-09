import React, { useState } from 'react';
import { AlertTriangle, ArrowLeft, Check, Sparkles } from 'lucide-react';
import type { ProjectRecord } from '@/types/domain';

interface AdvancedCopyConfirmViewProps {
  project: ProjectRecord;
  submitting: boolean;
  onBackToStudio: () => void;
  onSubmitAnswer: (payload: { answer?: string; skip?: boolean }) => Promise<void>;
  onConfirmCopy: (edits: Array<{ sectionId: string; editableCopy: string; userOverrideNote: string }>) => Promise<void>;
}

const ROLE_TAG: Record<string, string> = {
  catalog_main: '商品卡主图',
  catalog_aux: '商品卡附图',
  rich_detail: '富文本详情图',
};

const SHOT_ROLE_TAG: Record<string, string> = {
  hero_poster: '场景海报',
  usage_scene: '使用场景',
  feature_benefit: '核心卖点',
  spec_and_contents: '规格清单',
  state_or_comparison: '状态对比',
  bundle_overview: '套装总览',
  detail_closeup: '工艺细节',
};

export const AdvancedCopyConfirmView: React.FC<AdvancedCopyConfirmViewProps> = ({
  project,
  submitting,
  onBackToStudio,
  onSubmitAnswer,
  onConfirmCopy,
}) => {
  const [answerText, setAnswerText] = useState('');
  const [draftEdits, setDraftEdits] = useState<
    Record<string, { editableCopy: string; userOverrideNote: string }>
  >(() =>
    Object.fromEntries(
      project.sections.map((s) => [
        s.id,
        { editableCopy: s.editableCopy, userOverrideNote: s.userOverrideNote },
      ]),
    ),
  );

  const isWaitingInput = project.runStatus === 'WAITING_INPUT' && project.waitingQuestion;

  return (
    <div data-testid="advanced-copy-confirm" style={{ display: 'flex', flexDirection: 'column', height: '100%', overflow: 'hidden' }}>
      {/* Header */}
      <div
        style={{
          padding: '12px 20px',
          borderBottom: '1px solid var(--border-hairline)',
          background: 'var(--bg-surface)',
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'space-between',
        }}
      >
        <div style={{ display: 'flex', alignItems: 'center', gap: 12 }}>
          <button type="button" onClick={onBackToStudio} className="pill-btn" style={{ padding: '5px 10px', display: 'inline-flex', alignItems: 'center', gap: 4 }}>
            <ArrowLeft size={14} /> 返回工作台
          </button>
          <div>
            <div style={{ fontWeight: 600, fontSize: 15 }}>
              {isWaitingInput ? '补充商品真实参数' : '高级模式 · 俄语文案方案核对'}
            </div>
            <div style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>
              所有文字均为 Ozon 俄语商业展示文案，可在生图前人工微调
            </div>
          </div>
        </div>
        <span className="tabular-nums" style={{ fontSize: 12, color: 'var(--text-secondary)' }}>
          共 {project.sections.length} 张方案
        </span>
      </div>

      {/* Main Scroll Area */}
      <div style={{ flex: 1, overflowY: 'auto', padding: 20, display: 'flex', flexDirection: 'column', gap: 14 }}>
        {project.contentWarnings && project.contentWarnings.length > 0 && (
          <div
            data-testid="content-warnings-banner"
            className="surface-card"
            style={{
              padding: '10px 14px',
              background: 'var(--semantic-warning-bg)',
              border: '1px solid var(--semantic-warning)',
              display: 'flex',
              flexDirection: 'column',
              gap: 4,
              fontSize: 12,
              color: 'var(--semantic-warning)',
            }}
          >
            <div style={{ display: 'flex', alignItems: 'center', gap: 6, fontWeight: 600 }}>
              <AlertTriangle size={14} />
              <span>方案校验提示（建议确认后再出图）</span>
            </div>
            {project.contentWarnings.map((w, idx) => (
              <div key={idx} style={{ color: 'var(--text-primary)' }}>
                • {w}
              </div>
            ))}
          </div>
        )}
        {/* WAITING_INPUT Missing Parameters Card */}
        {isWaitingInput && project.waitingQuestion && (
          <div
            className="surface-card"
            style={{
              padding: 18,
              background: 'var(--semantic-warning-bg)',
              border: '1px solid var(--semantic-warning)',
              display: 'flex',
              flexDirection: 'column',
              gap: 10,
            }}
          >
            <div style={{ display: 'flex', alignItems: 'center', gap: 8, fontWeight: 600, color: 'var(--semantic-warning)' }}>
              <AlertTriangle size={16} />
              <span>需要补充真实资料（防编造参数保护）</span>
            </div>
            <div style={{ fontSize: 13 }}>{project.waitingQuestion.promptText}</div>
            <input
              type="text"
              value={answerText}
              onChange={(e) => setAnswerText(e.target.value)}
              placeholder={project.waitingQuestion.placeholder || '请输入真实参数值'}
              style={{
                width: '100%',
                padding: '8px 12px',
                borderRadius: 'var(--radius-card)',
                border: '1px solid var(--border-subtle)',
                background: 'var(--bg-surface)',
              }}
            />
            <div style={{ display: 'flex', gap: 10, justifyContent: 'flex-end' }}>
              <button
                type="button"
                disabled={submitting}
                onClick={() => void onSubmitAnswer({ skip: true })}
                className="pill-btn"
                style={{ padding: '7px 14px', background: 'var(--bg-surface)', border: '1px solid var(--border-subtle)' }}
              >
                按现有信息继续（不编造参数）
              </button>
              <button
                type="button"
                disabled={submitting || !answerText.trim()}
                onClick={() => void onSubmitAnswer({ answer: answerText })}
                className="gemini-btn-ai"
                style={{ padding: '7px 16px' }}
              >
                确认资料并继续
              </button>
            </div>
          </div>
        )}

        {/* Desensitized Russian Copy Cards (NO system prompts, NO Rule V13) */}
        {project.sections.map((section, idx) => {
          const edit = draftEdits[section.id] ?? {
            editableCopy: section.editableCopy,
            userOverrideNote: section.userOverrideNote,
          };
          const linkedRefs = project.references.filter((r) => section.referenceAssetIds.includes(r.id));

          return (
            <div
              key={section.id}
              className="surface-card"
              style={{
                padding: 16,
                display: 'grid',
                gridTemplateColumns: '220px 1fr',
                gap: 16,
              }}
            >
              {/* Left Visual Summary */}
              <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
                <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
                  <span className="tabular-nums" style={{ fontWeight: 700, fontSize: 13 }}>
                    第 {idx + 1} 张
                  </span>
                  <span
                    style={{
                      fontSize: 11,
                      padding: '2px 8px',
                      borderRadius: 9999,
                      background: 'var(--brand-pill-bg)',
                      color: 'var(--brand-pill-text)',
                      fontWeight: 500,
                    }}
                  >
                    {ROLE_TAG[section.imageRole] || section.imageRole}
                  </span>
                  {section.shotRole && SHOT_ROLE_TAG[section.shotRole] && (
                    <span
                      style={{
                        fontSize: 11,
                        padding: '2px 8px',
                        borderRadius: 9999,
                        background: 'var(--bg-elevated)',
                        color: 'var(--text-secondary)',
                        border: '1px solid var(--border-hairline)',
                        fontWeight: 500,
                      }}
                    >
                      {SHOT_ROLE_TAG[section.shotRole]}
                    </span>
                  )}
                </div>
                <div style={{ fontSize: 12, color: 'var(--text-secondary)' }}>{section.buyerQuestion}</div>
                <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
                  {(linkedRefs.length > 0 ? linkedRefs : project.references.slice(0, 1)).map((r) => (
                    <img
                      key={r.id}
                      src={r.previewUrl}
                      alt={r.fileName}
                      style={{
                        width: 48,
                        height: 64,
                        borderRadius: 8,
                        objectFit: 'cover',
                        border: '1px solid var(--border-hairline)',
                      }}
                    />
                  ))}
                </div>
              </div>

              {/* Right Editable Business Area */}
              <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
                <div>
                  <div style={{ fontSize: 11.5, color: 'var(--text-muted)', marginBottom: 2 }}>本图展示目标</div>
                  <div style={{ fontSize: 13, fontWeight: 500 }}>{section.objective}</div>
                </div>

                <div>
                  <label style={{ display: 'block', fontSize: 12, color: 'var(--text-secondary)', marginBottom: 4 }}>
                    画面俄语文案（可编辑 · ru-RU）
                  </label>
                  <textarea
                    rows={3}
                    value={edit.editableCopy}
                    onChange={(e) =>
                      setDraftEdits((prev) => ({
                        ...prev,
                        [section.id]: { ...edit, editableCopy: e.target.value },
                      }))
                    }
                    style={{
                      width: '100%',
                      padding: '8px 10px',
                      borderRadius: 'var(--radius-card)',
                      border: '1px solid var(--border-subtle)',
                      background: 'var(--bg-elevated)',
                    }}
                  />
                </div>

                <div>
                  <label style={{ display: 'block', fontSize: 12, color: 'var(--text-secondary)', marginBottom: 4 }}>
                    画面调整意图（可选）
                  </label>
                  <input
                    type="text"
                    value={edit.userOverrideNote}
                    onChange={(e) =>
                      setDraftEdits((prev) => ({
                        ...prev,
                        [section.id]: { ...edit, userOverrideNote: e.target.value },
                      }))
                    }
                    placeholder="例如：换深木纹桌面 / 减少文字遮挡"
                    style={{
                      width: '100%',
                      padding: '7px 10px',
                      borderRadius: 'var(--radius-card)',
                      border: '1px solid var(--border-subtle)',
                      background: 'var(--bg-elevated)',
                    }}
                  />
                </div>
              </div>
            </div>
          );
        })}
      </div>

      {/* Sticky Footer */}
      {!isWaitingInput && (
        <footer
          style={{
            padding: '10px 20px',
            background: 'var(--bg-surface)',
            borderTop: '1px solid var(--border-hairline)',
            display: 'flex',
            justifyContent: 'space-between',
            alignItems: 'center',
          }}
        >
          <button type="button" onClick={onBackToStudio} className="pill-btn" style={{ padding: '8px 16px', border: '1px solid var(--border-subtle)' }}>
            保存草稿并返回
          </button>
          <button
            type="button"
            disabled={submitting}
            onClick={() =>
              void onConfirmCopy(
                project.sections.map((s) => ({
                  sectionId: s.id,
                  editableCopy: draftEdits[s.id]?.editableCopy ?? s.editableCopy,
                  userOverrideNote: draftEdits[s.id]?.userOverrideNote ?? s.userOverrideNote,
                })),
              )
            }
            className="gemini-btn-ai tabular-nums"
            style={{ padding: '9px 20px', display: 'inline-flex', alignItems: 'center', gap: 7 }}
          >
            <Sparkles size={15} />
            <Check size={14} />
            <span>确认全部 {project.sections.length} 张方案并开始生图 · 冻结 {project.sections.length} 额度</span>
          </button>
        </footer>
      )}
    </div>
  );
};
