import React, { useState } from 'react';
import { Bell, ArrowUpCircle, Gem, LogOut, KeyRound, Minus, Square, X, ChevronDown } from 'lucide-react';
import type { ActiveRoute, AppUpdateInfo, QuotaSummary, UserProfile } from '@/types/domain';
import { isMacOSPlatform, tauriBridge } from '@/services/tauriBridge';

interface TitleBarProps {
  breadcrumb: string;
  user: UserProfile;
  quota: QuotaSummary;
  unreadAnnouncementCount: number;
  updateInfo: AppUpdateInfo;
  onOpenAnnouncements: () => void;
  onOpenRedeem: () => void;
  onNavigate: (route: ActiveRoute) => void;
  onOpenUpdateModal: () => void;
  onLogout: () => void;
}

export const TitleBar: React.FC<TitleBarProps> = ({
  breadcrumb,
  user,
  quota,
  unreadAnnouncementCount,
  updateInfo,
  onOpenAnnouncements,
  onOpenRedeem,
  onNavigate,
  onOpenUpdateModal,
  onLogout,
}) => {
  const [menuOpen, setMenuOpen] = useState(false);
  const macOS = isMacOSPlatform();

  return (
    <header
      data-testid="titlebar"
      data-platform={macOS ? 'macos' : 'windows'}
      style={{
        height: 44,
        minHeight: 44,
        display: 'flex',
        alignItems: 'center',
        justifyContent: 'space-between',
        paddingLeft: macOS ? 76 : 14,
        paddingRight: 10,
        background: 'var(--bg-window)',
        borderBottom: '1px solid var(--border-hairline)',
        userSelect: 'none',
      }}
    >
      {/* Left Brand + Breadcrumb */}
      <div style={{ display: 'flex', alignItems: 'center', gap: 10, minWidth: 0 }}>
        <span style={{ fontSize: 16 }}>🐻</span>
        <span style={{ fontWeight: 600, fontSize: 13.5, whiteSpace: 'nowrap' }}>
          熊掌柜Ozon工具箱
        </span>
        <span style={{ color: 'var(--text-muted)' }}>|</span>
        <span
          style={{
            fontSize: 12.5,
            color: 'var(--text-secondary)',
            whiteSpace: 'nowrap',
            overflow: 'hidden',
            textOverflow: 'ellipsis',
          }}
        >
          {breadcrumb}
        </span>
      </div>

      {/* Right Action Pills + Window Controls */}
      <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
        <button
          type="button"
          onClick={onOpenAnnouncements}
          className="pill-btn"
          style={{
            display: 'inline-flex',
            alignItems: 'center',
            gap: 5,
            padding: '4px 10px',
            background: 'var(--bg-surface)',
            border: '1px solid var(--border-hairline)',
            fontSize: 12,
          }}
          title="查看系统公告"
        >
          <Bell size={13} />
          <span>公告</span>
          {unreadAnnouncementCount > 0 && (
            <span
              className="tabular-nums"
              style={{
                background: 'var(--semantic-danger)',
                color: '#fff',
                borderRadius: 9999,
                padding: '0 5px',
                fontSize: 10.5,
                lineHeight: '16px',
                fontWeight: 600,
              }}
            >
              {unreadAnnouncementCount}
            </span>
          )}
        </button>

        {/* Pure Quota Redemption Pill (ZERO purchase links) */}
        <button
          type="button"
          onClick={onOpenRedeem}
          className="pill-btn tabular-nums"
          title={`冻结中 ${quota.frozenQuota} 张 · 点击快速输入兑换码`}
          style={{
            display: 'inline-flex',
            alignItems: 'center',
            gap: 6,
            padding: '4px 12px',
            background: quota.availableQuota === 0 ? 'var(--semantic-warning-bg)' : 'var(--bg-surface)',
            color: quota.availableQuota === 0 ? 'var(--semantic-warning)' : 'var(--text-primary)',
            border: '1px solid var(--border-hairline)',
            fontSize: 12,
            fontWeight: 500,
          }}
        >
          <Gem size={13} style={{ color: 'var(--brand-primary)' }} />
          <span>剩余: {quota.availableQuota}张 · 兑换码</span>
        </button>

        {updateInfo.available && (
          <button
            type="button"
            onClick={onOpenUpdateModal}
            className="pill-btn"
            style={{
              display: 'inline-flex',
              alignItems: 'center',
              gap: 4,
              padding: '4px 10px',
              background: 'var(--brand-pill-bg)',
              color: 'var(--brand-pill-text)',
              fontSize: 12,
              fontWeight: 600,
            }}
          >
            <ArrowUpCircle size={13} />
            <span>更新 {updateInfo.latestVersion}</span>
          </button>
        )}

        {/* User Avatar Dropdown */}
        <div style={{ position: 'relative' }}>
          <button
            type="button"
            onClick={() => setMenuOpen((o) => !o)}
            className="pill-btn tabular-nums"
            style={{
              display: 'inline-flex',
              alignItems: 'center',
              gap: 5,
              padding: '4px 10px',
              background: 'var(--bg-surface)',
              border: '1px solid var(--border-hairline)',
              fontSize: 12,
            }}
          >
            <span
              style={{
                width: 18,
                height: 18,
                borderRadius: 9999,
                background: 'var(--brand-pill-bg)',
                color: 'var(--brand-pill-text)',
                display: 'inline-flex',
                alignItems: 'center',
                justifyContent: 'center',
                fontSize: 11,
                fontWeight: 700,
              }}
            >
              熊
            </span>
            <span>{user.maskedPhone}</span>
            <ChevronDown size={12} />
          </button>

          {menuOpen && (
            <div
              className="surface-card"
              style={{
                position: 'absolute',
                right: 0,
                top: 36,
                width: 180,
                padding: 6,
                zIndex: 40,
                boxShadow: 'var(--shadow-modal)',
              }}
            >
              <div style={{ padding: '6px 10px', fontSize: 11, color: 'var(--text-muted)' }}>
                当前账号 {user.maskedPhone}
              </div>
              <button
                type="button"
                onClick={() => {
                  setMenuOpen(false);
                  onNavigate('settings');
                }}
                className="pill-btn"
                style={{
                  width: '100%',
                  display: 'flex',
                  alignItems: 'center',
                  gap: 8,
                  padding: '7px 10px',
                  fontSize: 12.5,
                  textAlign: 'left',
                }}
              >
                <KeyRound size={13} /> <span>修改密码与设置</span>
              </button>
              <button
                type="button"
                onClick={() => {
                  setMenuOpen(false);
                  onLogout();
                }}
                className="pill-btn"
                style={{
                  width: '100%',
                  display: 'flex',
                  alignItems: 'center',
                  gap: 8,
                  padding: '7px 10px',
                  fontSize: 12.5,
                  color: 'var(--semantic-danger)',
                  textAlign: 'left',
                }}
              >
                <LogOut size={13} /> <span>退出登录</span>
              </button>
            </div>
          )}
        </div>

        {/* Windows Custom Window Controls */}
        {!macOS && (
          <div style={{ display: 'flex', alignItems: 'center', marginLeft: 4 }}>
            <button
              type="button"
              aria-label="最小化"
              onClick={() => void tauriBridge.windowControl('minimize')}
              className="pill-btn"
              style={{ width: 28, height: 28, display: 'inline-flex', alignItems: 'center', justifyContent: 'center' }}
            >
              <Minus size={13} />
            </button>
            <button
              type="button"
              aria-label="最大化"
              onClick={() => void tauriBridge.windowControl('toggleMaximize')}
              className="pill-btn"
              style={{ width: 28, height: 28, display: 'inline-flex', alignItems: 'center', justifyContent: 'center' }}
            >
              <Square size={11} />
            </button>
            <button
              type="button"
              aria-label="关闭窗口"
              onClick={() => void tauriBridge.windowControl('close')}
              className="pill-btn"
              style={{ width: 28, height: 28, display: 'inline-flex', alignItems: 'center', justifyContent: 'center' }}
            >
              <X size={13} />
            </button>
          </div>
        )}
      </div>
    </header>
  );
};
