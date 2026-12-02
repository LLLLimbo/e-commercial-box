import React, { useEffect, useState } from 'react';
import { FolderOpen, HardDrive, KeyRound, Palette, RefreshCw, ShieldAlert, Trash2 } from 'lucide-react';
import { apiClient, APP_VERSION } from '@/services/apiClient';
import { getDefaultExportDir, tauriBridge, type CacheStats } from '@/services/tauriBridge';
import type { ThemeMode, UserProfile } from '@/types/domain';
import { formatBytes } from '@/utils/format';

interface SettingsViewProps {
  user: UserProfile;
  theme: ThemeMode;
  onChangeTheme: (mode: ThemeMode) => void;
  onCheckUpdates: () => Promise<void>;
  onLogout: () => void;
}

export const SettingsView: React.FC<SettingsViewProps> = ({
  user,
  theme,
  onChangeTheme,
  onCheckUpdates,
  onLogout,
}) => {
  const [cacheStats, setCacheStats] = useState<CacheStats | null>(null);
  const [newCacheDir, setNewCacheDir] = useState('');
  const [exportDir, setExportDir] = useState(() => getDefaultExportDir());
  const [oldPwd, setOldPwd] = useState('');
  const [newPwd, setNewPwd] = useState('');
  const [statusMsg, setStatusMsg] = useState<string | null>(null);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [cleanupModalMode, setCleanupModalMode] = useState<'redownloadable_7d' | 'all' | null>(null);

  const loadStats = async () => {
    const stats = await tauriBridge.cacheGetStats(user.id);
    setCacheStats(stats);
    setNewCacheDir(stats.cacheDir);
    const savedExport = await tauriBridge.getLocalSetting('default_export_dir', user.id);
    if (savedExport) setExportDir(savedExport);
  };

  useEffect(() => {
    void loadStats();
  }, [user.id]);

  const handleChangePassword = async (e: React.FormEvent) => {
    e.preventDefault();
    setStatusMsg(null);
    setErrorMsg(null);
    try {
      await apiClient.changePassword(oldPwd, newPwd);
      setOldPwd('');
      setNewPwd('');
      setStatusMsg('登录密码已更新，多端凭证将在下次刷新后生效');
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '修改密码失败');
    }
  };

  const handleMigrateCacheDir = async () => {
    if (!newCacheDir.trim()) return;
    const res = await tauriBridge.cacheChangeDir(newCacheDir.trim());
    await loadStats();
    setStatusMsg(`已迁移 ${res.migratedFiles} 个缓存文件（${formatBytes(res.migratedBytes)}）至 ${res.newDir}`);
  };

  const handleCleanup = async (mode: 'redownloadable_7d' | 'all') => {
    const res = await tauriBridge.cacheCleanup(user.id, mode);
    setCleanupModalMode(null);
    await loadStats();
    setStatusMsg(`已清理 ${res.deletedCount} 个本地缓存文件，释放 ${formatBytes(res.freedBytes)} 空间`);
  };

  return (
    <div style={{ display: 'flex', flexDirection: 'column', height: '100%', padding: 20, gap: 16, overflowY: 'auto' }}>
      <h1 style={{ margin: 0, fontSize: 18, fontWeight: 600 }}>系统设置</h1>

      {statusMsg && (
        <div style={{ padding: '8px 14px', borderRadius: 12, background: 'var(--semantic-success-bg)', color: 'var(--semantic-success)', fontSize: 12.5 }}>
          {statusMsg}
        </div>
      )}
      {errorMsg && (
        <div style={{ padding: '8px 14px', borderRadius: 12, background: 'var(--semantic-danger-bg)', color: 'var(--semantic-danger)', fontSize: 12.5 }}>
          {errorMsg}
        </div>
      )}

      {/* Appearance & Export */}
      <section className="surface-card" style={{ padding: 18, display: 'flex', flexDirection: 'column', gap: 14 }}>
        <div style={{ display: 'flex', alignItems: 'center', gap: 8, fontWeight: 600, fontSize: 14 }}>
          <Palette size={16} style={{ color: 'var(--brand-primary)' }} />
          <span>界面与外观</span>
        </div>

        <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', flexWrap: 'wrap', gap: 10 }}>
          <span style={{ color: 'var(--text-secondary)' }}>主题模式（Gemini 浅色默认 / 深色 / 跟随系统）</span>
          <div style={{ display: 'flex', gap: 8 }}>
            {(
              [
                { value: 'light', label: '浅色（默认）' },
                { value: 'dark', label: '深色模式' },
                { value: 'system', label: '跟随系统' },
              ] as Array<{ value: ThemeMode; label: string }>
            ).map((opt) => {
              const active = theme === opt.value;
              return (
                <button
                  key={opt.value}
                  type="button"
                  onClick={() => onChangeTheme(opt.value)}
                  className="pill-btn"
                  style={{
                    padding: '6px 14px',
                    fontSize: 12.5,
                    fontWeight: active ? 600 : 400,
                    background: active ? 'var(--brand-pill-bg)' : 'var(--bg-elevated)',
                    color: active ? 'var(--brand-pill-text)' : 'var(--text-secondary)',
                    border: '1px solid var(--border-hairline)',
                  }}
                >
                  {opt.label}
                </button>
              );
            })}
          </div>
        </div>

        <div style={{ display: 'flex', alignItems: 'center', gap: 10 }}>
          <span style={{ color: 'var(--text-secondary)', whiteSpace: 'nowrap' }}>默认导出文件夹</span>
          <input
            type="text"
            value={exportDir}
            onChange={(e) => setExportDir(e.target.value)}
            style={{
              flex: 1,
              padding: '7px 10px',
              borderRadius: 'var(--radius-card)',
              border: '1px solid var(--border-subtle)',
              background: 'var(--bg-elevated)',
            }}
          />
          <button
            type="button"
            onClick={async () => {
              await tauriBridge.setLocalSetting('default_export_dir', exportDir, user.id);
              setStatusMsg('默认导出路径已保存');
            }}
            className="pill-btn"
            style={{ padding: '7px 14px', border: '1px solid var(--border-subtle)' }}
          >
            保存路径
          </button>
        </div>
      </section>

      {/* Local Cache & Storage */}
      <section className="surface-card" style={{ padding: 18, display: 'flex', flexDirection: 'column', gap: 12 }}>
        <div style={{ display: 'flex', alignItems: 'center', gap: 8, fontWeight: 600, fontSize: 14 }}>
          <HardDrive size={16} style={{ color: 'var(--brand-primary)' }} />
          <span>本地缓存与存储</span>
        </div>

        <div className="tabular-nums" style={{ display: 'flex', gap: 16, flexWrap: 'wrap', fontSize: 12.5, color: 'var(--text-secondary)' }}>
          <span>总占用：{formatBytes(cacheStats?.totalBytes ?? 0)} ({cacheStats?.totalCount ?? 0} 个文件)</span>
          <span>7天内可重下：{formatBytes(cacheStats?.redownloadableBytes ?? 0)}</span>
          <span>仅本机留存（云端已超7天）：{formatBytes(cacheStats?.expiredOnlyBytes ?? 0)}</span>
        </div>

        <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
          <input
            type="text"
            value={newCacheDir}
            onChange={(e) => setNewCacheDir(e.target.value)}
            style={{
              flex: 1,
              padding: '7px 10px',
              borderRadius: 'var(--radius-card)',
              border: '1px solid var(--border-subtle)',
              background: 'var(--bg-elevated)',
            }}
          />
          <button type="button" onClick={handleMigrateCacheDir} className="pill-btn" style={{ padding: '7px 14px', border: '1px solid var(--border-subtle)' }}>
            更改目录并迁移
          </button>
          <button
            type="button"
            onClick={() => setStatusMsg(`当前缓存目录：${cacheStats?.cacheDir}`)}
            className="pill-btn"
            style={{ padding: '7px 12px', border: '1px solid var(--border-subtle)', display: 'inline-flex', alignItems: 'center', gap: 4 }}
          >
            <FolderOpen size={13} /> 打开缓存文件夹
          </button>
        </div>

        <div style={{ display: 'flex', gap: 10 }}>
          <button
            type="button"
            onClick={() => setCleanupModalMode('redownloadable_7d')}
            className="pill-btn"
            style={{ padding: '7px 14px', border: '1px solid var(--border-subtle)', display: 'inline-flex', alignItems: 'center', gap: 5 }}
          >
            <Trash2 size={13} /> 仅清理 7 天内可重下缓存
          </button>
          <button
            type="button"
            onClick={() => setCleanupModalMode('all')}
            className="pill-btn"
            style={{
              padding: '7px 14px',
              background: 'var(--semantic-danger-bg)',
              color: 'var(--semantic-danger)',
              display: 'inline-flex',
              alignItems: 'center',
              gap: 5,
            }}
          >
            <Trash2 size={13} /> 清理全部本地缓存
          </button>
        </div>
      </section>

      {/* Account & Security */}
      <section className="surface-card" style={{ padding: 18, display: 'flex', flexDirection: 'column', gap: 12 }}>
        <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
          <div style={{ display: 'flex', alignItems: 'center', gap: 8, fontWeight: 600, fontSize: 14 }}>
            <KeyRound size={16} style={{ color: 'var(--brand-primary)' }} />
            <span>账号与安全</span>
          </div>
          <button type="button" onClick={onLogout} className="pill-btn" style={{ padding: '5px 12px', color: 'var(--semantic-danger)' }}>
            退出当前登录
          </button>
        </div>
        <div className="tabular-nums" style={{ fontSize: 12.5, color: 'var(--text-secondary)' }}>
          当前绑定手机号：{user.maskedPhone}（支持同一账号在多台 Windows / macOS 电脑同时在线）
        </div>
        <form onSubmit={handleChangePassword} style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
          <input
            type="password"
            value={oldPwd}
            onChange={(e) => setOldPwd(e.target.value)}
            placeholder="原密码"
            style={{ padding: '7px 10px', borderRadius: 'var(--radius-card)', border: '1px solid var(--border-subtle)', background: 'var(--bg-elevated)' }}
          />
          <input
            type="password"
            value={newPwd}
            onChange={(e) => setNewPwd(e.target.value)}
            placeholder="新密码（8-32位含字母数字）"
            style={{ padding: '7px 10px', borderRadius: 'var(--radius-card)', border: '1px solid var(--border-subtle)', background: 'var(--bg-elevated)', width: 220 }}
          />
          <button type="submit" className="pill-btn" style={{ padding: '7px 16px', background: 'var(--brand-pill-bg)', color: 'var(--brand-pill-text)', fontWeight: 600 }}>
            修改登录密码
          </button>
        </form>
      </section>

      {/* Software Update & About */}
      <section className="surface-card" style={{ padding: 18, display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
        <div>
          <div style={{ fontWeight: 600, fontSize: 14 }}>软件版本与更新</div>
          <div className="tabular-nums" style={{ fontSize: 12, color: 'var(--text-muted)', marginTop: 2 }}>
            熊掌柜Ozon工具箱 v{APP_VERSION} · Windows & macOS 双端签名更新支持
          </div>
        </div>
        <button
          type="button"
          onClick={() => void onCheckUpdates()}
          className="pill-btn"
          style={{ padding: '7px 16px', border: '1px solid var(--border-subtle)', display: 'inline-flex', alignItems: 'center', gap: 6 }}
        >
          <RefreshCw size={13} /> 手动检查更新
        </button>
      </section>

      {/* Cleanup Warning Modal (7-day permanent loss alert) */}
      {cleanupModalMode && (
        <div
          role="dialog"
          aria-modal="true"
          style={{
            position: 'fixed',
            inset: 0,
            background: 'rgba(0,0,0,0.48)',
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'center',
            zIndex: 70,
          }}
        >
          <div className="surface-card" style={{ width: 440, padding: 24, boxShadow: 'var(--shadow-modal)' }}>
            <div style={{ display: 'flex', alignItems: 'center', gap: 8, color: 'var(--semantic-warning)', marginBottom: 10 }}>
              <ShieldAlert size={18} />
              <h3 style={{ margin: 0, fontSize: 16 }}>确认清理本地缓存？</h3>
            </div>
            <p style={{ margin: '0 0 18px', fontSize: 13, color: 'var(--text-secondary)', lineHeight: '20px' }}>
              {cleanupModalMode === 'all'
                ? '清理全部本地缓存仅释放本机磁盘空间，不会删除云端作品记录；但若作品已超过 7 天云端自动清理期，清理本机缓存后将永久无法再次找回图片！'
                : '将清理 7 天内仍可在云端重新下载的本地缓存文件，后续查看时可按需重新拉取。'}
            </p>
            <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 10 }}>
              <button type="button" onClick={() => setCleanupModalMode(null)} className="pill-btn" style={{ padding: '7px 16px' }}>
                取消
              </button>
              <button
                type="button"
                onClick={() => void handleCleanup(cleanupModalMode)}
                className="pill-btn"
                style={{ padding: '7px 18px', background: 'var(--semantic-danger)', color: '#fff', fontWeight: 600 }}
              >
                确认清理
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
};
