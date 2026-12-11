import React from 'react';
import {
  AlertCircle,
  Check,
  Clock,
  Sparkles,
} from 'lucide-react';
import type { ProjectSection } from '@/types/domain';

interface ResultFilmstripProps {
  heroSections: ProjectSection[];
  detailSections: ProjectSection[];
  activeSectionId?: string;
  onSelectSection: (sectionId: string) => void;
}

export const ResultFilmstrip: React.FC<ResultFilmstripProps> = ({
  heroSections,
  detailSections,
  activeSectionId,
  onSelectSection,
}) => (
  <aside
    style={{
      borderRight: '1px solid var(--border-hairline)',
      background: 'var(--bg-sidebar)',
      overflowY: 'auto',
      padding: 10,
      display: 'flex',
      flexDirection: 'column',
      gap: 12,
    }}
  >
    {[
      { label: `商品卡 (${heroSections.length})`, items: heroSections },
      { label: `详情图 (${detailSections.length})`, items: detailSections },
    ]
      .filter((g) => g.items.length > 0)
      .map((group) => (
        <div key={group.label} style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
          <div style={{ fontSize: 11.5, fontWeight: 600, color: 'var(--text-muted)', paddingLeft: 2 }}>
            {group.label}
          </div>
          {group.items.map((sec) => {
            const isSel = sec.id === activeSectionId;
            const ver = sec.versions.find((v) => v.assetId === sec.currentAssetId) ?? sec.versions.at(-1);
            return (
              <button
                key={sec.id}
                type="button"
                onClick={() => onSelectSection(sec.id)}
                className={`filmstrip-item ${isSel ? 'is-selected' : ''}`}
              >
                <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', fontSize: 11.5 }}>
                  <span className="tabular-nums" style={{ fontWeight: 600, color: isSel ? 'var(--brand-pill-text)' : 'var(--text-primary)' }}>
                    {sec.orderIndex + 1}. {sec.imageRole === 'catalog_main' ? '主图' : sec.kind === 'HERO' ? '附图' : '详情'}
                  </span>
                  {sec.status === 'ready' && (
                    <span
                      style={{
                        width: 15,
                        height: 15,
                        borderRadius: 9999,
                        background: isSel ? 'var(--brand-primary)' : 'var(--semantic-success-bg)',
                        color: isSel ? '#ffffff' : 'var(--semantic-success)',
                        display: 'inline-flex',
                        alignItems: 'center',
                        justifyContent: 'center',
                      }}
                    >
                      <Check size={10} strokeWidth={2.75} />
                    </span>
                  )}
                  {sec.status === 'queued' && <Clock size={12} style={{ color: 'var(--brand-primary)' }} />}
                  {sec.status === 'generating' && <Sparkles size={12} className="gemini-sparkle-spin" style={{ color: 'var(--brand-primary)' }} />}
                  {sec.status === 'failed' && <AlertCircle size={12} style={{ color: 'var(--semantic-danger)' }} />}
                </div>
                <div style={{ width: '100%', aspectRatio: '3 / 4', borderRadius: 8, overflow: 'hidden', background: 'var(--bg-canvas)' }}>
                  {sec.status === 'queued' ? (
                    <div
                      style={{
                        width: '100%',
                        height: '100%',
                        display: 'flex',
                        flexDirection: 'column',
                        alignItems: 'center',
                        justifyContent: 'center',
                        gap: 4,
                        padding: 6,
                        background: 'var(--brand-pill-bg)',
                        color: 'var(--brand-pill-text)',
                        fontSize: 11,
                        fontWeight: 600,
                      }}
                    >
                      <Clock size={16} />
                      <span className="tabular-nums">
                        {sec.queuePosition ? `排队第 ${sec.queuePosition} 位` : '排队中'}
                      </span>
                    </div>
                  ) : sec.status === 'generating' ? (
                    <div className="gemini-shimmer-box" style={{ width: '100%', height: '100%' }} />
                  ) : ver ? (
                    <img src={ver.imageUrl} alt={sec.title} style={{ width: '100%', height: '100%', objectFit: 'cover' }} />
                  ) : (
                    <div style={{ width: '100%', height: '100%', display: 'flex', alignItems: 'center', justifyContent: 'center', fontSize: 11, color: 'var(--text-muted)' }}>
                      {sec.status === 'failed' ? '失败' : '等待'}
                    </div>
                  )}
                </div>
              </button>
            );
          })}
        </div>
      ))}
  </aside>
);
