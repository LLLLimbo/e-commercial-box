import React from 'react';
import { ChevronLeft, ChevronRight, MessageCircle, Plus, Sparkles, Zap } from 'lucide-react';
import type { ProjectRecord, SupportGroupItem } from '@/types/domain';

interface SecondarySidebarProps {
  collapsed: boolean;
  onToggleCollapse: () => void;
  projects: ProjectRecord[];
  activeProjectId: string | null;
  supportGroups: SupportGroupItem[];
  onCreateNew: () => void;
  onSelectProject: (project: ProjectRecord) => void;
  onSelectSupportGroup: (group: SupportGroupItem) => void;
}

export const SecondarySidebar: React.FC<SecondarySidebarProps> = ({
  collapsed,
  onToggleCollapse,
  projects,
  activeProjectId,
  supportGroups,
  onCreateNew,
  onSelectProject,
  onSelectSupportGroup,
}) => {
  const runningProjects = projects.filter(
    (p) =>
      p.runStatus === 'PENDING' ||
      p.runStatus === 'RUNNING' ||
      p.runStatus === 'WAITING_INPUT' ||
      p.runStatus === 'WAITING_PROMPTS' ||
      p.sections.some((s) => s.status === 'queued' || s.status === 'generating'),
  );

  if (collapsed) {
    return (
      <aside
        style={{
          width: 40,
          minWidth: 40,
          background: 'var(--bg-window)',
          borderRight: '1px solid var(--border-hairline)',
          display: 'flex',
          flexDirection: 'column',
          alignItems: 'center',
          paddingTop: 10,
          gap: 10,
        }}
      >
        <button
          type="button"
          onClick={onToggleCollapse}
          className="pill-btn"
          title="展开侧边栏"
          style={{ width: 28, height: 28, display: 'inline-flex', alignItems: 'center', justifyContent: 'center' }}
        >
          <ChevronRight size={16} />
        </button>
        <button
          type="button"
          onClick={onCreateNew}
          className="pill-btn"
          title="新建 Ozon 详情图"
          style={{
            width: 30,
            height: 30,
            background: 'var(--brand-pill-bg)',
            color: 'var(--brand-pill-text)',
            display: 'inline-flex',
            alignItems: 'center',
            justifyContent: 'center',
          }}
        >
          <Plus size={16} />
        </button>
      </aside>
    );
  }

  return (
    <aside
      style={{
        width: 220,
        minWidth: 220,
        background: 'var(--bg-window)',
        borderRight: '1px solid var(--border-hairline)',
        display: 'flex',
        flexDirection: 'column',
        justifyContent: 'space-between',
        padding: '12px 10px',
        overflow: 'hidden',
      }}
    >
      {/* Top Context Navigation */}
      <div style={{ display: 'flex', flexDirection: 'column', gap: 10, minHeight: 0, flex: 1 }}>
        <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', padding: '0 4px' }}>
          <span style={{ fontSize: 13, fontWeight: 600, color: 'var(--text-primary)' }}>
            Ozon 一键详情图
          </span>
          <button
            type="button"
            onClick={onToggleCollapse}
            className="pill-btn"
            title="折叠侧边栏"
            style={{ width: 24, height: 24, display: 'inline-flex', alignItems: 'center', justifyContent: 'center', color: 'var(--text-muted)' }}
          >
            <ChevronLeft size={15} />
          </button>
        </div>

        <button
          type="button"
          onClick={onCreateNew}
          className="gemini-btn-ai"
          style={{
            width: '100%',
            padding: '8px 12px',
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'center',
            gap: 6,
            fontSize: 12.5,
          }}
        >
          <Sparkles size={14} />
          <span>新建 Ozon 详情图</span>
        </button>

        <div
          className="elevated-card"
          style={{
            padding: '7px 10px',
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'space-between',
            fontSize: 12,
          }}
        >
          <span style={{ display: 'inline-flex', alignItems: 'center', gap: 6, color: 'var(--text-secondary)' }}>
            <Zap size={13} style={{ color: 'var(--brand-primary)' }} /> 进行中任务
          </span>
          <span
            className="tabular-nums"
            style={{
              padding: '0 7px',
              borderRadius: 9999,
              background: runningProjects.length > 0 ? 'var(--brand-pill-bg)' : 'var(--bg-hover)',
              color: runningProjects.length > 0 ? 'var(--brand-pill-text)' : 'var(--text-muted)',
              fontWeight: 600,
              fontSize: 11,
            }}
          >
            {runningProjects.length}
          </span>
        </div>

        <div style={{ fontSize: 11.5, color: 'var(--text-muted)', padding: '2px 6px', fontWeight: 500 }}>
          最近作品
        </div>
        <div style={{ overflowY: 'auto', display: 'flex', flexDirection: 'column', gap: 3, flex: 1 }}>
          {projects.slice(0, 8).map((proj) => {
            const active = proj.id === activeProjectId;
            return (
              <button
                key={proj.id}
                type="button"
                onClick={() => onSelectProject(proj)}
                className="pill-btn"
                style={{
                  width: '100%',
                  padding: '6px 10px',
                  display: 'flex',
                  alignItems: 'center',
                  justifyContent: 'space-between',
                  gap: 6,
                  textAlign: 'left',
                  background: active ? 'var(--brand-pill-bg)' : 'transparent',
                  color: active ? 'var(--brand-pill-text)' : 'var(--text-primary)',
                }}
              >
                <span
                  style={{
                    fontSize: 12,
                    fontWeight: active ? 600 : 400,
                    overflow: 'hidden',
                    textOverflow: 'ellipsis',
                    whiteSpace: 'nowrap',
                  }}
                >
                  {proj.name}
                </span>
                <span className="tabular-nums" style={{ fontSize: 11, color: 'var(--text-muted)', flexShrink: 0 }}>
                  {proj.heroCount + proj.detailCount}张
                </span>
              </button>
            );
          })}
        </div>
      </div>

      {/* Bottom Pinned: WeChat Support Groups (Requirement 12) */}
      <div
        className="elevated-card"
        data-testid="support-groups-card"
        style={{
          padding: 10,
          marginTop: 10,
          display: 'flex',
          flexDirection: 'column',
          gap: 6,
        }}
      >
        <div style={{ display: 'flex', alignItems: 'center', gap: 6, fontSize: 12, fontWeight: 600 }}>
          <MessageCircle size={14} style={{ color: 'var(--semantic-success)' }} />
          <span>售后微信交流群</span>
        </div>
        {supportGroups.map((group) => {
          const isOpen = group.joinStatus === 'open';
          return (
            <button
              key={group.id}
              type="button"
              onClick={() => onSelectSupportGroup(group)}
              className="pill-btn"
              style={{
                width: '100%',
                padding: '5px 8px',
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'space-between',
                fontSize: 11.5,
                textAlign: 'left',
              }}
            >
              <span style={{ display: 'inline-flex', alignItems: 'center', gap: 6, minWidth: 0 }}>
                <span
                  style={{
                    width: 7,
                    height: 7,
                    borderRadius: 9999,
                    background: isOpen ? 'var(--semantic-success)' : 'var(--text-muted)',
                    flexShrink: 0,
                  }}
                />
                <span style={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                  {group.name}
                </span>
              </span>
              <span
                style={{
                  fontSize: 10.5,
                  padding: '0 6px',
                  borderRadius: 9999,
                  background: isOpen ? 'var(--semantic-success-bg)' : 'var(--bg-hover)',
                  color: isOpen ? 'var(--semantic-success)' : 'var(--text-muted)',
                  flexShrink: 0,
                }}
              >
                {isOpen ? '可加' : '已满'}
              </span>
            </button>
          );
        })}
        <div style={{ fontSize: 10.5, color: 'var(--text-muted)', textAlign: 'center', paddingTop: 2 }}>
          点击任意群查看高清扫码二维码
        </div>
      </div>
    </aside>
  );
};
