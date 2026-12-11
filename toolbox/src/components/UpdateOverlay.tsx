import React from 'react';
import { ArrowUpCircle, X } from 'lucide-react';
import type { AppUpdateInfo } from '@/types/domain';

interface UpdateOverlayProps {
  updateInfo: AppUpdateInfo;
  modalOpen: boolean;
  onCloseBubble: () => void;
  onOpenModal: () => void;
  onInstallUpdate: () => void;
}

export const UpdateOverlay: React.FC<UpdateOverlayProps> = ({
  updateInfo,
  modalOpen,
  onCloseBubble,
  onOpenModal,
  onInstallUpdate,
}) => {
  if (!updateInfo.available) return null;

  if (updateInfo.isForce || modalOpen) {
    const pct = updateInfo.downloadPercent ?? 0;
    return (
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
          zIndex: 80,
        }}
      >
        <div className="surface-card modal-panel" style={{ width: 460, padding: 24, boxShadow: 'var(--shadow-modal)' }}>
          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 10 }}>
            <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
              <ArrowUpCircle size={20} style={{ color: 'var(--brand-primary)' }} />
              <h3 style={{ margin: 0, fontSize: 16 }}>
                {updateInfo.isForce ? '发现必须升级的版本' : '发现新版本'} · v{updateInfo.latestVersion}
              </h3>
            </div>
            {!updateInfo.isForce && (
              <button type="button" onClick={onCloseBubble} className="pill-btn" style={{ padding: 4 }}>
                <X size={16} />
              </button>
            )}
          </div>
          <div className="tabular-nums" style={{ fontSize: 12, color: 'var(--text-muted)', marginBottom: 12 }}>
            当前版本：v{updateInfo.currentVersion} → 最新版本：v{updateInfo.latestVersion}
          </div>
          <div
            className="elevated-card"
            style={{ padding: 12, fontSize: 12.5, color: 'var(--text-secondary)', lineHeight: '20px', marginBottom: 16 }}
          >
            {updateInfo.notes || '包含性能优化与 Ozon 俄语细节图兼容性改进。'}
          </div>
          {updateInfo.downloading && (
            <div style={{ marginBottom: 14 }}>
              <div style={{ height: 6, borderRadius: 9999, background: 'var(--bg-hover)', overflow: 'hidden' }}>
                <div
                  style={{
                    width: `${pct}%`,
                    height: '100%',
                    background: 'var(--brand-primary)',
                    transition: 'width 200ms ease',
                  }}
                />
              </div>
              <div className="tabular-nums" style={{ fontSize: 11.5, color: 'var(--text-muted)', marginTop: 4 }}>
                正在校验签名并下载安装包 {pct.toFixed(0)}%...
              </div>
            </div>
          )}
          <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 10 }}>
            {!updateInfo.isForce && (
              <button type="button" onClick={onCloseBubble} className="studio-btn-secondary" style={{ padding: '8px 16px' }}>
                稍后更新
              </button>
            )}
            <button
              type="button"
              disabled={updateInfo.downloading}
              onClick={onInstallUpdate}
              className="gemini-btn-ai"
              style={{ padding: '8px 18px' }}
            >
              {updateInfo.downloading ? '正在下载...' : '立即下载并重启安装'}
            </button>
          </div>
        </div>
      </div>
    );
  }

  return (
    <div
      className="surface-card modal-panel"
      style={{
        position: 'fixed',
        right: 20,
        bottom: 20,
        width: 300,
        padding: 14,
        zIndex: 50,
        boxShadow: 'var(--shadow-modal)',
      }}
    >
      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 6 }}>
        <span style={{ fontWeight: 600, fontSize: 13 }}>发现新版本 v{updateInfo.latestVersion}</span>
        <button type="button" onClick={onCloseBubble} className="pill-btn" style={{ padding: 2 }}>
          <X size={14} />
        </button>
      </div>
      <div style={{ fontSize: 12, color: 'var(--text-secondary)', marginBottom: 10 }}>
        已通过 Ed25519 数字签名校验，支持一键安装。
      </div>
      <button type="button" onClick={onOpenModal} className="gemini-btn-ai" style={{ padding: '6px 14px', fontSize: 12 }}>
        查看更新详情
      </button>
    </div>
  );
};
