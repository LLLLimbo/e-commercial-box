import React, { useState } from 'react';
import { CheckCircle2, Gem, ShieldCheck } from 'lucide-react';
import type { QuotaChangeType, QuotaLedgerItem, QuotaSummary, RedeemResult } from '@/types/domain';
import { formatRedemptionCode, formatShortDateTime, isCompleteRedemptionCode } from '@/utils/format';

interface QuotaCenterViewProps {
  quota: QuotaSummary;
  ledger: QuotaLedgerItem[];
  onRedeem: (code: string) => Promise<RedeemResult>;
}

const CHANGE_TYPE_LABELS: Record<QuotaChangeType, string> = {
  redeem: '兑换充值',
  reserve: '生图预占',
  deduct: '生图扣费',
  release: '失败退还',
  admin_adjust: '人工调账',
};

export const QuotaCenterView: React.FC<QuotaCenterViewProps> = ({ quota, ledger, onRedeem }) => {
  const [code, setCode] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [success, setSuccess] = useState<RedeemResult | null>(null);
  const [loading, setLoading] = useState(false);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    setSuccess(null);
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
      setError(err instanceof Error ? err.message : '核销失败');
    } finally {
      setLoading(false);
    }
  };

  return (
    <div style={{ display: 'flex', flexDirection: 'column', height: '100%', padding: 20, gap: 16, overflowY: 'auto' }}>
      <h1 style={{ margin: 0, fontSize: 18, fontWeight: 600 }}>额度中心与兑换码核销</h1>

      {/* Asset Overview Card */}
      <div className="surface-card card-enter" style={{ padding: 20, display: 'flex', flexDirection: 'column', gap: 14 }}>
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: 16 }}>
          <div>
            <div style={{ fontSize: 12.5, color: 'var(--text-secondary)', marginBottom: 4 }}>
              当前可用额度（永久有效）
            </div>
            <div className="tabular-nums" style={{ fontSize: 30, fontWeight: 700, display: 'flex', alignItems: 'baseline', gap: 8 }}>
              <Gem size={24} style={{ color: 'var(--brand-primary)' }} />
              <span>{quota.availableQuota} 张</span>
            </div>
          </div>

          <div style={{ display: 'flex', gap: 24 }}>
            <div className="elevated-card" style={{ padding: '10px 18px' }}>
              <div style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>任务冻结中</div>
              <div className="tabular-nums" style={{ fontSize: 18, fontWeight: 600 }}>{quota.frozenQuota} 张</div>
            </div>
            <div className="elevated-card" style={{ padding: '10px 18px' }}>
              <div style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>累计已生成</div>
              <div className="tabular-nums" style={{ fontSize: 18, fontWeight: 600 }}>{quota.totalGenerated} 张</div>
            </div>
          </div>
        </div>

        <div
          style={{
            padding: '9px 14px',
            borderRadius: 12,
            background: 'var(--semantic-success-bg)',
            color: 'var(--semantic-success)',
            fontSize: 12.5,
            display: 'flex',
            alignItems: 'center',
            gap: 8,
          }}
        >
          <ShieldCheck size={16} />
          <span>仅当图片生成成功并保存至云端后扣除额度；任何失败或中途取消均全额自动退还。</span>
        </div>
      </div>

      {/* Pure Redemption Code Box (ZERO purchase/payment links) */}
      <div className="surface-card card-enter" style={{ padding: 20, display: 'flex', flexDirection: 'column', gap: 12, animationDelay: '50ms' }}>
        <div style={{ fontWeight: 600, fontSize: 14 }}>兑换码核销</div>
        <form onSubmit={handleSubmit} style={{ display: 'flex', gap: 10, alignItems: 'center' }}>
          <input
            type="text"
            value={code}
            onChange={(e) => setCode(formatRedemptionCode(e.target.value))}
            placeholder="粘贴或输入 16 位兑换码（XXXX-XXXX-XXXX-XXXX）"
            className="studio-input tabular-nums"
            style={{
              flex: 1,
              width: 'auto',
              padding: '10px 16px',
              borderRadius: 9999,
              fontSize: 14,
              letterSpacing: '0.06em',
              fontWeight: 600,
            }}
          />
          <button type="submit" disabled={loading} className="gemini-btn-ai" style={{ padding: '10px 24px' }}>
            {loading ? '兑换中...' : '立即兑换'}
          </button>
        </form>

        {error && (
          <div style={{ fontSize: 12.5, color: 'var(--semantic-danger)' }}>{error}</div>
        )}
        {success && (
          <div
            style={{
              padding: '10px 14px',
              borderRadius: 12,
              background: 'var(--semantic-success-bg)',
              color: 'var(--semantic-success)',
              display: 'flex',
              alignItems: 'center',
              gap: 8,
              fontSize: 13,
              fontWeight: 600,
            }}
          >
            <CheckCircle2 size={16} />
            <span className="tabular-nums">
              成功兑换【{success.packageName}】+{success.addedQuota} 张额度 · 永久有效（当前余额 {success.availableQuota} 张）
            </span>
          </div>
        )}
      </div>

      {/* Quota Ledger Table */}
      <div className="surface-card card-enter" style={{ padding: 16, display: 'flex', flexDirection: 'column', gap: 10, animationDelay: '100ms' }}>
        <div style={{ fontWeight: 600, fontSize: 14 }}>额度流水明细</div>
        {ledger.length === 0 ? (
          <div style={{ padding: 24, textAlign: 'center', color: 'var(--text-muted)' }}>
            暂无流水记录，核销兑换码后可在此追溯每一笔额度变动。
          </div>
        ) : (
          <table style={{ width: '100%', borderCollapse: 'collapse', fontSize: 12.5 }}>
            <thead>
              <tr style={{ textAlign: 'left', color: 'var(--text-muted)', borderBottom: '1px solid var(--border-hairline)' }}>
                <th style={{ padding: '8px 6px', fontWeight: 500 }}>时间</th>
                <th style={{ padding: '8px 6px', fontWeight: 500 }}>变动类型</th>
                <th style={{ padding: '8px 6px', fontWeight: 500 }}>变动张数</th>
                <th style={{ padding: '8px 6px', fontWeight: 500 }}>关联作品 / 说明</th>
                <th style={{ padding: '8px 6px', fontWeight: 500, textAlign: 'right' }}>流水后可用余额</th>
              </tr>
            </thead>
            <tbody>
              {ledger.map((row) => (
                <tr key={row.id} style={{ borderBottom: '1px solid var(--border-hairline)' }}>
                  <td className="tabular-nums" style={{ padding: '9px 6px', color: 'var(--text-secondary)' }}>
                    {formatShortDateTime(row.createdAt)}
                  </td>
                  <td style={{ padding: '9px 6px', fontWeight: 500 }}>{CHANGE_TYPE_LABELS[row.changeType]}</td>
                  <td
                    className="tabular-nums"
                    style={{
                      padding: '9px 6px',
                      fontWeight: 600,
                      color:
                        row.deltaAvailable > 0
                          ? 'var(--semantic-success)'
                          : row.deltaAvailable < 0
                            ? 'var(--text-primary)'
                            : 'var(--text-muted)',
                    }}
                  >
                    {row.deltaAvailable > 0
                      ? `+${row.deltaAvailable}`
                      : row.deltaAvailable !== 0
                        ? row.deltaAvailable
                        : row.deltaFrozen < 0 && row.changeType === 'deduct'
                          ? '-1 (解冻实扣)'
                          : '0'}
                  </td>
                  <td style={{ padding: '9px 6px', color: 'var(--text-secondary)' }}>
                    {row.projectName ? `${row.projectName} · ` : ''}
                    {row.description}
                  </td>
                  <td className="tabular-nums" style={{ padding: '9px 6px', textAlign: 'right', fontWeight: 600 }}>
                    {row.balanceAfter} 张
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
    </div>
  );
};
