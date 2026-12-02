import React from 'react';
import { Calculator, FolderKanban, Gem, Image as ImageIcon, Search, Settings } from 'lucide-react';
import { TOOLBOX_REGISTRY, type ToolboxModule } from '@/tools/registry';
import type { ActiveRoute } from '@/types/domain';

interface ToolRailProps {
  activeToolId: string;
  activeRoute: ActiveRoute;
  onSelectTool: (toolId: string) => void;
  onSelectGlobalRoute: (route: 'library' | 'quota' | 'settings') => void;
}

function renderToolIcon(icon: ToolboxModule['icon']) {
  if (icon === 'image') return <ImageIcon size={18} />;
  if (icon === 'calculator') return <Calculator size={17} />;
  return <Search size={17} />;
}

export const ToolRail: React.FC<ToolRailProps> = ({
  activeToolId,
  activeRoute,
  onSelectTool,
  onSelectGlobalRoute,
}) => {
  const isToolSectionActive =
    activeRoute === 'studio' || activeRoute === 'confirm-copy' || activeRoute === 'result';

  return (
    <aside
      aria-label="一级工具栏"
      style={{
        width: 64,
        minWidth: 64,
        background: 'var(--bg-window)',
        borderRight: '1px solid var(--border-hairline)',
        display: 'flex',
        flexDirection: 'column',
        justifyContent: 'space-between',
        alignItems: 'center',
        padding: '12px 6px',
      }}
    >
      {/* Top: Ozon Ecosystem Tools */}
      <div style={{ display: 'flex', flexDirection: 'column', alignItems: 'center', gap: 8, width: '100%' }}>
        {TOOLBOX_REGISTRY.map((mod, idx) => {
          const isActive = isToolSectionActive && activeToolId === mod.id;
          const disabled = mod.status === 'coming_soon';
          return (
            <React.Fragment key={mod.id}>
              {idx === 1 && (
                <div
                  style={{
                    width: 32,
                    borderTop: '1px dashed var(--border-subtle)',
                    margin: '4px 0',
                  }}
                />
              )}
              <button
                type="button"
                disabled={disabled}
                onClick={() => !disabled && onSelectTool(mod.id)}
                title={disabled ? `${mod.name}（敬请期待）` : mod.name}
                style={{
                  width: 52,
                  padding: '8px 4px',
                  borderRadius: 14,
                  display: 'flex',
                  flexDirection: 'column',
                  alignItems: 'center',
                  gap: 3,
                  background: isActive ? 'var(--brand-pill-bg)' : 'transparent',
                  color: isActive
                    ? 'var(--brand-pill-text)'
                    : disabled
                      ? 'var(--text-muted)'
                      : 'var(--text-secondary)',
                  opacity: disabled ? 0.55 : 1,
                }}
              >
                {renderToolIcon(mod.icon)}
                <span style={{ fontSize: 10.5, fontWeight: isActive ? 600 : 500, lineHeight: '13px' }}>
                  {mod.shortName}
                </span>
                {disabled && (
                  <span style={{ fontSize: 9, color: 'var(--text-muted)', lineHeight: '11px' }}>
                    敬请期待
                  </span>
                )}
              </button>
            </React.Fragment>
          );
        })}
      </div>

      {/* Bottom: Global Shell Routes */}
      <div style={{ display: 'flex', flexDirection: 'column', alignItems: 'center', gap: 6, width: '100%' }}>
        {[
          { route: 'library' as const, label: '作品库', icon: <FolderKanban size={18} /> },
          { route: 'quota' as const, label: '额度', icon: <Gem size={18} /> },
          { route: 'settings' as const, label: '设置', icon: <Settings size={18} /> },
        ].map((item) => {
          const isActive = activeRoute === item.route;
          return (
            <button
              key={item.route}
              type="button"
              onClick={() => onSelectGlobalRoute(item.route)}
              title={item.label}
              style={{
                width: 52,
                padding: '8px 4px',
                borderRadius: 14,
                display: 'flex',
                flexDirection: 'column',
                alignItems: 'center',
                gap: 3,
                background: isActive ? 'var(--brand-pill-bg)' : 'transparent',
                color: isActive ? 'var(--brand-pill-text)' : 'var(--text-secondary)',
              }}
            >
              {item.icon}
              <span style={{ fontSize: 10.5, fontWeight: isActive ? 600 : 500 }}>{item.label}</span>
            </button>
          );
        })}
      </div>
    </aside>
  );
};
