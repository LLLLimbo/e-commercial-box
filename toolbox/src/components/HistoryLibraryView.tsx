import React, { useMemo, useState } from 'react';
import { CloudDownload, HardDrive, Search, Trash2 } from 'lucide-react';
import type { ProjectRecord } from '@/types/domain';
import { formatBytes, formatShortDateTime } from '@/utils/format';
import { evaluateRetention } from '@/utils/retention';

type FilterMode = 'all' | 'running' | 'completed' | 'warning' | 'expired';

interface HistoryLibraryViewProps {
  projects: ProjectRecord[];
  onOpenProject: (project: ProjectRecord) => void;
  onPullFromCloud: (projectId: string) => void;
  onDeleteProject: (projectId: string) => Promise<void>;
  onCreateNew: () => void;
}

export const HistoryLibraryView: React.FC<HistoryLibraryViewProps> = ({
  projects,
  onOpenProject,
  onPullFromCloud,
  onDeleteProject,
  onCreateNew,
}) => {
  const [query, setQuery] = useState('');
  const [filter, setFilter] = useState<FilterMode>('all');
  const [pendingDelete, setPendingDelete] = useState<ProjectRecord | null>(null);
  const [deleting, setDeleting] = useState(false);

  const filtered = useMemo(() => {
    return projects.filter((p) => {
      if (query.trim() && !p.name.toLowerCase().includes(query.trim().toLowerCase())) {
        return false;
      }
      const ret = evaluateRetention(p.expiresAt, p.isCachedLocally);
      if (filter === 'running') {
        return p.runStatus === 'RUNNING' || p.runStatus === 'WAITING_INPUT' || p.runStatus === 'WAITING_PROMPTS';
      }
      if (filter === 'completed') return p.runStatus === 'COMPLETED' || p.runStatus === 'PARTIAL';
      if (filter === 'warning') return ret.tier === 'warning';
      if (filter === 'expired') return ret.isExpired;
      return true;
    });
  }, [projects, query, filter]);

  return (
    <div style={{ display: 'flex', flexDirection: 'column', height: '100%', padding: 20, gap: 16, overflow: 'hidden' }}>
      {/* Toolbar */}
      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 12, flexWrap: 'wrap' }}>
        <div style={{ display: 'flex', alignItems: 'center', gap: 10 }}>
          <h1 style={{ margin: 0, fontSize: 18, fontWeight: 600 }}>历史作品库</h1>
          <span className="tabular-nums" style={{ fontSize: 12, color: 'var(--text-muted)' }}>
            共 {projects.length} 套作品（支持多端同步）
          </span>
        </div>

        <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
          <div style={{ position: 'relative' }}>
            <Search size={14} style={{ position: 'absolute', left: 12, top: 10, color: 'var(--text-muted)', pointerEvents: 'none' }} />
            <input
              type="text"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="按作品名称搜索..."
              className="studio-input"
              style={{
                padding: '6px 12px 6px 32px',
                borderRadius: 9999,
                width: 210,
              }}
            />
          </div>

          {(
            [
              { id: 'all', label: '全部' },
              { id: 'running', label: '进行中' },
              { id: 'completed', label: '已完成' },
              { id: 'warning', label: '7天临期' },
              { id: 'expired', label: '已超期只读' },
            ] as Array<{ id: FilterMode; label: string }>
          ).map((f) => {
            const active = filter === f.id;
            return (
              <button
                key={f.id}
                type="button"
                onClick={() => setFilter(f.id)}
                className="pill-btn"
                style={{
                  padding: '5px 13px',
                  fontSize: 12,
                  fontWeight: active ? 600 : 400,
                  background: active ? 'var(--brand-solid-gradient)' : 'var(--bg-surface)',
                  color: active ? '#ffffff' : 'var(--text-secondary)',
                  border: active ? '1px solid transparent' : '1px solid var(--border-hairline)',
                  boxShadow: active ? '0 2px 10px rgba(37, 99, 235, 0.35)' : 'none',
                }}
              >
                {f.label}
              </button>
            );
          })}
        </div>
      </div>

      {/* Grid */}
      <div style={{ flex: 1, overflowY: 'auto', paddingRight: 2 }}>
        {filtered.length === 0 ? (
          <div className="surface-card card-enter" style={{ padding: 40, textAlign: 'center', marginTop: 20 }}>
            <div style={{ fontSize: 14, fontWeight: 600, marginBottom: 6 }}>暂无匹配的历史作品</div>
            <div style={{ fontSize: 12.5, color: 'var(--text-muted)', marginBottom: 14 }}>
              您可以切换筛选条件，或立即新建一套 Ozon 俄语详情图。
            </div>
            <button type="button" onClick={onCreateNew} className="gemini-btn-ai" style={{ padding: '8px 18px' }}>
              新建 Ozon 详情图
            </button>
          </div>
        ) : (
          <div
            style={{
              display: 'grid',
              gridTemplateColumns: 'repeat(auto-fill, minmax(248px, 1fr))',
              gap: 18,
              paddingBottom: 18,
              paddingTop: 4,
            }}
          >
            {filtered.map((proj, idx) => {
              const ret = evaluateRetention(proj.expiresAt, proj.isCachedLocally);
              const cover =
                proj.coverImageUrl ||
                proj.sections[0]?.versions.at(-1)?.imageUrl ||
                proj.references[0]?.previewUrl;
              return (
                <div
                  key={proj.id}
                  className="project-card card-enter"
                  style={{ animationDelay: `${Math.min(idx, 10) * 40}ms` }}
                >
                  <button
                    type="button"
                    onClick={() => onOpenProject(proj)}
                    className="project-card-cover"
                    style={{
                      position: 'relative',
                      width: '100%',
                      aspectRatio: '3 / 4',
                      background: 'var(--bg-canvas)',
                      padding: 0,
                      overflow: 'hidden',
                    }}
                  >
                    {cover ? (
                      <img src={cover} alt={proj.name} style={{ width: '100%', height: '100%', objectFit: 'cover' }} />
                    ) : (
                      <div style={{ padding: 20, color: 'var(--text-muted)' }}>暂无预览</div>
                    )}
                    <span
                      className="tabular-nums"
                      style={{
                        position: 'absolute',
                        top: 10,
                        right: 10,
                        padding: '3px 10px',
                        borderRadius: 9999,
                        background: 'rgba(9, 12, 19, 0.72)',
                        backdropFilter: 'blur(8px)',
                        border: '1px solid rgba(255, 255, 255, 0.14)',
                        color: '#F8FAFC',
                        fontSize: 11,
                        fontWeight: 600,
                      }}
                    >
                      {proj.heroCount}+{proj.detailCount}张
                    </span>
                  </button>

                  <div style={{ padding: 13, display: 'flex', flexDirection: 'column', gap: 8 }}>
                    <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 6 }}>
                      <div
                        style={{
                          fontWeight: 600,
                          fontSize: 13.5,
                          overflow: 'hidden',
                          textOverflow: 'ellipsis',
                          whiteSpace: 'nowrap',
                        }}
                      >
                        {proj.name}
                      </div>
                      <button
                        type="button"
                        aria-label={`删除作品 ${proj.name}`}
                        onClick={() => setPendingDelete(proj)}
                        className="pill-btn"
                        style={{ padding: 5, color: 'var(--text-muted)', flexShrink: 0 }}
                      >
                        <Trash2 size={14} />
                      </button>
                    </div>

                    <div className="tabular-nums" style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>
                      创建于 {formatShortDateTime(proj.createdAt)}
                    </div>

                    <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 6, flexWrap: 'wrap', paddingTop: 2 }}>
                      <span
                        className="tabular-nums"
                        style={{
                          fontSize: 11,
                          padding: '2px 9px',
                          borderRadius: 9999,
                          fontWeight: 500,
                          background:
                            ret.tier === 'safe'
                              ? 'var(--semantic-success-bg)'
                              : ret.tier === 'warning'
                                ? 'var(--semantic-warning-bg)'
                                : 'var(--bg-hover)',
                          color:
                            ret.tier === 'safe'
                              ? 'var(--semantic-success)'
                              : ret.tier === 'warning'
                                ? 'var(--semantic-warning)'
                                : 'var(--text-secondary)',
                        }}
                      >
                        {ret.shortCardBadge}
                      </span>

                      {proj.isCachedLocally ? (
                        <span
                          className="tabular-nums"
                          style={{
                            fontSize: 11,
                            color: 'var(--text-muted)',
                            display: 'inline-flex',
                            alignItems: 'center',
                            gap: 4,
                          }}
                        >
                          <HardDrive size={11} /> 已缓存 ({formatBytes(proj.cachedBytes)})
                        </span>
                      ) : !ret.isExpired ? (
                        <button
                          type="button"
                          onClick={() => onPullFromCloud(proj.id)}
                          style={{
                            fontSize: 11,
                            color: 'var(--brand-primary-hover)',
                            fontWeight: 600,
                            display: 'inline-flex',
                            alignItems: 'center',
                            gap: 3,
                          }}
                        >
                          <CloudDownload size={11} /> 未缓存（点击拉取）
                        </button>
                      ) : (
                        <span style={{ fontSize: 11, color: 'var(--text-muted)' }}>无本地缓存</span>
                      )}
                    </div>
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </div>

      {/* Strong Cloud Soft-Delete Confirmation Modal */}
      {pendingDelete && (
        <div
          role="dialog"
          aria-modal="true"
          className="modal-backdrop"
          style={{
            position: 'fixed',
            inset: 0,
            background: 'rgba(0,0,0,0.55)',
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'center',
            zIndex: 70,
          }}
        >
          <div className="surface-card modal-panel" style={{ width: 440, padding: 24, boxShadow: 'var(--shadow-modal)' }}>
            <h3 style={{ margin: '0 0 10px', fontSize: 16 }}>确认删除作品「{pendingDelete.name}」？</h3>
            <p style={{ margin: '0 0 18px', fontSize: 13, color: 'var(--text-secondary)', lineHeight: '20px' }}>
              确定删除该作品吗？删除后将从您的所有登录设备同步移除（已消耗额度流水不受影响）。若仅想释放本机硬盘空间，请前往「设置 → 清理本地缓存」。
            </p>
            <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 10 }}>
              <button type="button" onClick={() => setPendingDelete(null)} className="studio-btn-secondary" style={{ padding: '7px 16px' }}>
                取消
              </button>
              <button
                type="button"
                disabled={deleting}
                onClick={async () => {
                  setDeleting(true);
                  try {
                    await onDeleteProject(pendingDelete.id);
                    setPendingDelete(null);
                  } finally {
                    setDeleting(false);
                  }
                }}
                className="pill-btn"
                style={{
                  padding: '7px 18px',
                  background: 'var(--semantic-danger)',
                  color: '#fff',
                  fontWeight: 600,
                }}
              >
                {deleting ? '删除中...' : '确认多端移除'}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
};
