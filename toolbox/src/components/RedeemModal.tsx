import React, { useState } from 'react';
import { CheckCircle2, Gem, X } from 'lucide-react';
import { formatRedemptionCode, isCompleteRedemptionCode } from '@/utils/format';
import type { RedeemResult } from '@/types/domain';

interface RedeemModalProps {
  open: boolean;
  onClose: () => void;
  onRedeem: (code: string) => Promise<RedeemResult>;
}

export const RedeemModal: React.FC<RedeemModalProps> = ({ open, onClose, onRedeem }) => {
  const [code, setCode] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [success, setSuccess] = useState<RedeemResult | null>(null);
  const [loading, setLoading] = useState(false);

  if (!open) return null;

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    if (!isCompleteRedemptionCode(code)) {
      setError('请输入完整的 16 位兑换码（XXXX-XXXX-XXXX-XXXX）');
      return;
    }
    setLoading(true);
    try {
      const res = await onRedeem(code);
      setSuccess(res);
      setCode('');
    } catch (err) {
      setError(err instanceof Error ? err.message : '兑换失败');
    } finally {
      setLoading(false);
    }
  };

  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-label="兑换码激活额度"
      style={{
        position: 'fixed',
        inset: 0,
        background: 'rgba(0,0,0,0.45)',
        display: 'flex',
        alignItems: 'center',
        justifyContent: 'center',
        zIndex: 65,
      }}
    >
      <div className="surface-card" style={{ width: 420, padding: 24, boxShadow: 'var(--shadow-modal)' }}>
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 12 }}>
          <div style={{ display: 'flex', alignItems: 'center', gap: 8, fontSize: 15, fontWeight: 600 }}>
            <Gem size={16} style={{ color: 'var(--brand-primary)' }} />
            <span>输入兑换码激活永久额度</span>
          </div>
          <button type="button" onClick={onClose} className="pill-btn" style={{ padding: 4 }}>
            <X size={16} />
          </button>
        </div>

        {success ? (
          <div style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
            <div
              style={{
                padding: 14,
                borderRadius: 12,
                background: 'var(--semantic-success-bg)',
                color: 'var(--semantic-success)',
                display: 'flex',
                alignItems: 'center',
                gap: 10,
              }}
            >
              <CheckCircle2 size={20} />
              <div>
                <div style={{ fontWeight: 600 }}>成功兑换【{success.packageName}】</div>
                <div className="tabular-nums" style={{ fontSize: 12 }}>
                  +{success.addedQuota} 张额度 · 当前可用 {success.availableQuota} 张 · 永久有效
                </div>
              </div>
            </div>
            <button
              type="button"
              onClick={() => {
                setSuccess(null);
                onClose();
              }}
              className="gemini-btn-ai"
              style={{ padding: '9px 16px' }}
            >
              继续创作
            </button>
          </div>
        ) : (
          <form onSubmit={handleSubmit} style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
            <p style={{ margin: 0, fontSize: 12.5, color: 'var(--text-secondary)' }}>
              支持自动忽略空格与小写转大写；核销后已上传的商品素材与资料保留不丢失。
            </p>
            <input
              type="text"
              value={code}
              onChange={(e) => setCode(formatRedemptionCode(e.target.value))}
              placeholder="XXXX-XXXX-XXXX-XXXX"
              className="tabular-nums"
              style={{
                width: '100%',
                padding: '10px 14px',
                borderRadius: 'var(--radius-card)',
                border: '1px solid var(--border-subtle)',
                background: 'var(--bg-elevated)',
                fontSize: 15,
                letterSpacing: '0.08em',
                textAlign: 'center',
                fontWeight: 600,
              }}
            />
            {error && (
              <div style={{ fontSize: 12, color: 'var(--semantic-danger)' }}>{error}</div>
            )}
            <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8 }}>
              <button type="button" onClick={onClose} className="pill-btn" style={{ padding: '8px 14px' }}>
                取消
              </button>
              <button type="submit" disabled={loading} className="gemini-btn-ai" style={{ padding: '8px 18px' }}>
                {loading ? '核销中...' : '立即兑换'}
              </button>
            </div>
          </form>
        )}
      </div>
    </div>
  );
};
