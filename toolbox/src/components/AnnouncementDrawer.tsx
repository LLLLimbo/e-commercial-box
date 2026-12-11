import React from 'react';
import { AlertTriangle, Bell, Check, Info, X } from 'lucide-react';
import type { AnnouncementItem } from '@/types/domain';
import { formatShortDateTime } from '@/utils/format';

interface AnnouncementDrawerProps {
  open: boolean;
  announcements: AnnouncementItem[];
  readIds: string[];
  onClose: () => void;
  onMarkRead: (id: string) => void;
}

export const AnnouncementDrawer: React.FC<AnnouncementDrawerProps> = ({
  open,
  announcements,
  readIds,
  onClose,
  onMarkRead,
}) => {
  if (!open) return null;

  return (
    <div
      className="modal-backdrop"
      style={{
        position: 'fixed',
        inset: 0,
        background: 'rgba(0,0,0,0.45)',
        display: 'flex',
        justifyContent: 'flex-end',
        zIndex: 55,
      }}
    >
      <div
        className="surface-card drawer-panel"
        style={{
          width: 380,
          height: '100%',
          borderRadius: '16px 0 0 16px',
          padding: 20,
          display: 'flex',
          flexDirection: 'column',
          gap: 14,
          boxShadow: 'var(--shadow-modal)',
        }}
      >
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
          <div style={{ display: 'flex', alignItems: 'center', gap: 8, fontSize: 15, fontWeight: 600 }}>
            <Bell size={16} style={{ color: 'var(--brand-primary)' }} />
            <span>系统公告中心</span>
          </div>
          <button type="button" onClick={onClose} aria-label="关闭公告抽屉" className="pill-btn" style={{ padding: 5 }}>
            <X size={16} />
          </button>
        </div>

        <div style={{ overflowY: 'auto', display: 'flex', flexDirection: 'column', gap: 10, flex: 1 }}>
          {announcements.map((ann) => {
            const isRead = readIds.includes(ann.id);
            return (
              <div
                key={ann.id}
                className="elevated-card"
                style={{
                  padding: 12,
                  display: 'flex',
                  flexDirection: 'column',
                  gap: 6,
                  opacity: isRead ? 0.78 : 1,
                }}
              >
                <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 6 }}>
                  <span style={{ display: 'inline-flex', alignItems: 'center', gap: 5, fontWeight: 600, fontSize: 13 }}>
                    {ann.level === 'urgent' || ann.level === 'warning' ? (
                      <AlertTriangle size={14} style={{ color: 'var(--semantic-warning)' }} />
                    ) : (
                      <Info size={14} style={{ color: 'var(--brand-primary)' }} />
                    )}
                    <span>{ann.title}</span>
                  </span>
                  {!isRead && (
                    <button
                      type="button"
                      onClick={() => onMarkRead(ann.id)}
                      className="pill-btn"
                      style={{
                        fontSize: 11,
                        padding: '2px 8px',
                        background: 'var(--brand-pill-bg)',
                        color: 'var(--brand-pill-text)',
                      }}
                    >
                      <Check size={11} /> 标为已读
                    </button>
                  )}
                </div>
                <div style={{ fontSize: 12.5, color: 'var(--text-secondary)', lineHeight: '19px' }}>
                  {ann.bodyMd}
                </div>
                <div className="tabular-nums" style={{ fontSize: 11, color: 'var(--text-muted)' }}>
                  发布时间：{formatShortDateTime(ann.startsAt)}
                </div>
              </div>
            );
          })}
        </div>
      </div>
    </div>
  );
};

interface UrgentAnnouncementModalProps {
  announcement: AnnouncementItem | null;
  onAcknowledge: (id: string) => void;
}

export const UrgentAnnouncementModal: React.FC<UrgentAnnouncementModalProps> = ({
  announcement,
  onAcknowledge,
}) => {
  if (!announcement) return null;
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
        zIndex: 70,
      }}
    >
      <div className="surface-card modal-panel" style={{ width: 440, padding: 24, boxShadow: 'var(--shadow-modal)' }}>
        <div style={{ display: 'flex', alignItems: 'center', gap: 8, marginBottom: 10 }}>
          <AlertTriangle size={18} style={{ color: 'var(--semantic-warning)' }} />
          <h3 style={{ margin: 0, fontSize: 16 }}>{announcement.title}</h3>
        </div>
        <p style={{ fontSize: 13, color: 'var(--text-secondary)', lineHeight: '21px', margin: '0 0 18px' }}>
          {announcement.bodyMd}
        </p>
        <div style={{ display: 'flex', justifyContent: 'flex-end' }}>
          <button
            type="button"
            onClick={() => onAcknowledge(announcement.id)}
            className="gemini-btn-ai"
            style={{ padding: '8px 20px' }}
          >
            我已知晓
          </button>
        </div>
      </div>
    </div>
  );
};
