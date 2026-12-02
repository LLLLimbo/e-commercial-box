import React, { useState } from 'react';
import { RefreshCw, X } from 'lucide-react';
import { QRCodeSVG } from 'qrcode.react';
import type { SupportGroupItem } from '@/types/domain';

interface SupportGroupModalProps {
  group: SupportGroupItem | null;
  onClose: () => void;
  onRefreshQr: () => Promise<void>;
}

export const SupportGroupModal: React.FC<SupportGroupModalProps> = ({
  group,
  onClose,
  onRefreshQr,
}) => {
  const [refreshing, setRefreshing] = useState(false);

  if (!group) return null;

  const handleRefresh = async () => {
    setRefreshing(true);
    try {
      await onRefreshQr();
    } finally {
      setRefreshing(false);
    }
  };

  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-label={`售后微信群二维码-${group.name}`}
      style={{
        position: 'fixed',
        inset: 0,
        background: 'rgba(0,0,0,0.45)',
        display: 'flex',
        alignItems: 'center',
        justifyContent: 'center',
        zIndex: 60,
      }}
    >
      <div
        className="surface-card"
        style={{
          width: 360,
          height: 440,
          padding: 20,
          display: 'flex',
          flexDirection: 'column',
          justifyContent: 'space-between',
          boxShadow: 'var(--shadow-modal)',
        }}
      >
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start' }}>
          <div>
            <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
              <span style={{ fontSize: 16, fontWeight: 600 }}>{group.name}</span>
              {group.tag && (
                <span
                  style={{
                    fontSize: 11,
                    padding: '1px 8px',
                    borderRadius: 9999,
                    background: 'var(--brand-pill-bg)',
                    color: 'var(--brand-pill-text)',
                    fontWeight: 500,
                  }}
                >
                  {group.tag}
                </span>
              )}
            </div>
            <p style={{ margin: '6px 0 0', fontSize: 12, color: 'var(--text-secondary)', lineHeight: '17px' }}>
              {group.description}
            </p>
          </div>
          <button type="button" onClick={onClose} aria-label="关闭弹窗" className="pill-btn" style={{ padding: 4 }}>
            <X size={16} />
          </button>
        </div>

        {/* 220x220 QR Code with clean white safe margin */}
        <div
          style={{
            display: 'flex',
            flexDirection: 'column',
            alignItems: 'center',
            justifyContent: 'center',
            gap: 8,
          }}
        >
          <div
            style={{
              width: 220,
              height: 220,
              padding: 14,
              borderRadius: 14,
              background: '#FFFFFF',
              border: '1px solid var(--border-hairline)',
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'center',
            }}
          >
            <QRCodeSVG
              value={group.qrPublicUrl}
              size={192}
              level="M"
              bgColor="#FFFFFF"
              fgColor="#1F1F1F"
            />
          </div>
          <span style={{ fontSize: 11, color: 'var(--text-muted)' }}>
            {group.joinStatus === 'open' ? '微信扫一扫立即加入（占位演示二维码）' : '该群暂满，可尝试刷新或选择其他开放群'}
          </span>
        </div>

        <button
          type="button"
          onClick={handleRefresh}
          disabled={refreshing}
          className="pill-btn"
          style={{
            width: '100%',
            padding: '9px 14px',
            background: 'var(--bg-elevated)',
            border: '1px solid var(--border-subtle)',
            display: 'inline-flex',
            alignItems: 'center',
            justifyContent: 'center',
            gap: 6,
            fontWeight: 600,
          }}
        >
          <RefreshCw size={14} className={refreshing ? 'gemini-sparkle-spin' : undefined} />
          <span>{refreshing ? '刷新中...' : '🔄 刷新最新二维码'}</span>
        </button>
      </div>
    </div>
  );
};
