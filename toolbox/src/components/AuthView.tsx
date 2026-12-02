import React, { useEffect, useState } from 'react';
import { Eye, EyeOff, KeyRound, Lock, ShieldCheck, Smartphone, Sparkles } from 'lucide-react';
import { apiClient } from '@/services/apiClient';
import { tauriBridge } from '@/services/tauriBridge';
import type { UserProfile } from '@/types/domain';
import { makeSvgDataUri } from '@/utils/format';
import { evaluatePasswordStrength, isValidCnPhone } from '@/utils/validation';

type AuthMode = 'login' | 'register' | 'reset';

interface AuthViewProps {
  onAuthenticated: (user: UserProfile) => void;
}

const SHOWCASE_CARD_A = makeSvgDataUri(
  'ТЕРМОС 500 МЛ',
  'Сталь 304 · Тепло 12 ч',
  'OZON 3:4',
  { bg1: '#EFF4FB', bg2: '#D3E3FD', accent: '#1A73E8' },
);
const SHOWCASE_CARD_B = makeSvgDataUri(
  'УВЛАЖНИТЕЛЬ',
  'Тихий 28 дБ · USB-C',
  'ХИТ ПРОДАЖ',
  { bg1: '#F3F0FB', bg2: '#E4DCF7', accent: '#7B4BB7' },
);

export const AuthView: React.FC<AuthViewProps> = ({ onAuthenticated }) => {
  const [mode, setMode] = useState<AuthMode>('login');
  const [phone, setPhone] = useState('13812348888');
  const [password, setPassword] = useState('Ozon2026!');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [smsCode, setSmsCode] = useState('');
  const [rememberPhone, setRememberPhone] = useState(true);
  const [agreeTerms, setAgreeTerms] = useState(true);
  const [showPwd, setShowPwd] = useState(false);
  const [countdown, setCountdown] = useState(0);
  const [error, setError] = useState<string | null>(null);
  const [infoMsg, setInfoMsg] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    void tauriBridge.getLocalSetting('remembered_phone').then((saved) => {
      if (saved) setPhone(saved);
    });
  }, []);

  useEffect(() => {
    if (countdown <= 0) return;
    const timer = window.setInterval(() => {
      setCountdown((prev) => (prev <= 1 ? 0 : prev - 1));
    }, 1000);
    return () => window.clearInterval(timer);
  }, [countdown]);

  const strength = evaluatePasswordStrength(password);

  const handleSendSms = async () => {
    setError(null);
    setInfoMsg(null);
    if (!isValidCnPhone(phone)) {
      setError('请输入有效的 11 位中国大陆手机号');
      return;
    }
    try {
      const res = await apiClient.sendSmsCode(phone, mode === 'reset' ? 'reset_password' : 'register');
      setCountdown(res.cooldownSeconds || 60);
      setInfoMsg('阿里云短信验证码已发送（演示环境任意 6 位数字即可验证）');
    } catch (err) {
      setError(err instanceof Error ? err.message : '验证码发送失败');
    }
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    setInfoMsg(null);

    if (!isValidCnPhone(phone)) {
      setError('请输入有效的 11 位中国大陆手机号');
      return;
    }

    if (mode === 'login') {
      if (!password) {
        setError('请输入登录密码');
        return;
      }
    } else {
      if (smsCode.trim().length !== 6) {
        setError('请输入 6 位短信验证码');
        return;
      }
      if (!strength.valid) {
        setError(strength.label);
        return;
      }
      if (mode === 'register') {
        if (password !== confirmPassword) {
          setError('两次输入的密码不一致');
          return;
        }
        if (!agreeTerms) {
          setError('请先阅读并同意用户协议与隐私政策');
          return;
        }
      }
    }

    setSubmitting(true);
    try {
      if (mode === 'login') {
        const { user } = await apiClient.login(phone, password);
        await tauriBridge.setLocalSetting('remembered_phone', rememberPhone ? phone : '');
        onAuthenticated(user);
      } else if (mode === 'register') {
        const { user } = await apiClient.register(phone, smsCode, password);
        onAuthenticated(user);
      } else {
        await apiClient.resetPassword(phone, smsCode, password);
        setMode('login');
        setInfoMsg('密码已重置，请使用新密码重新登录');
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : '操作失败，请稍后重试');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div
      style={{
        height: '100vh',
        width: '100vw',
        display: 'flex',
        alignItems: 'center',
        justifyContent: 'center',
        background: 'var(--bg-window)',
        padding: 24,
      }}
    >
      <div
        className="surface-card"
        style={{
          width: 820,
          minHeight: 520,
          display: 'grid',
          gridTemplateColumns: '45% 55%',
          overflow: 'hidden',
          boxShadow: 'var(--shadow-modal)',
        }}
      >
        {/* Left 45% Gemini Brand Card */}
        <div
          style={{
            background: 'linear-gradient(155deg, #0D2D6B 0%, #1A4FA8 55%, #3B368A 100%)',
            color: '#FFFFFF',
            padding: '28px 24px',
            display: 'flex',
            flexDirection: 'column',
            justifyContent: 'space-between',
            position: 'relative',
          }}
        >
          <div>
            <div style={{ display: 'flex', alignItems: 'center', gap: 10, marginBottom: 14 }}>
              <span
                style={{
                  width: 34,
                  height: 34,
                  borderRadius: 10,
                  background: 'rgba(255,255,255,0.16)',
                  display: 'inline-flex',
                  alignItems: 'center',
                  justifyContent: 'center',
                  fontSize: 18,
                }}
              >
                🐻
              </span>
              <div>
                <div style={{ fontSize: 16, fontWeight: 700, letterSpacing: '0.01em' }}>
                  熊掌柜Ozon工具箱
                </div>
                <div style={{ fontSize: 11, color: 'rgba(255,255,255,0.75)' }}>
                  Bear Ozon AI Desktop Studio · v1.0.0
                </div>
              </div>
            </div>
            <p style={{ fontSize: 12.5, lineHeight: '19px', color: 'rgba(255,255,255,0.88)', margin: 0 }}>
              专为 Ozon 卖家打造的俄语 3:4 商品卡与详情图工作台。纯俄语输出、失败零扣费、本地极速缓存。
            </p>
          </div>

          <div style={{ display: 'flex', gap: 12, alignItems: 'center', justifyContent: 'center', my: 12 } as React.CSSProperties}>
            <img
              src={SHOWCASE_CARD_A}
              alt="Ozon 俄语主图示例"
              style={{
                width: 116,
                aspectRatio: '3 / 4',
                borderRadius: 12,
                boxShadow: '0 10px 24px rgba(0,0,0,0.32)',
                transform: 'rotate(-3deg)',
                objectFit: 'cover',
              }}
            />
            <img
              src={SHOWCASE_CARD_B}
              alt="Ozon 俄语附图示例"
              style={{
                width: 116,
                aspectRatio: '3 / 4',
                borderRadius: 12,
                boxShadow: '0 10px 24px rgba(0,0,0,0.32)',
                transform: 'rotate(3deg) translateY(8px)',
                objectFit: 'cover',
              }}
            />
          </div>

          <div style={{ display: 'flex', flexDirection: 'column', gap: 6, fontSize: 11.5, color: 'rgba(255,255,255,0.86)' }}>
            <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
              <Sparkles size={13} /> <span>固定 Ozon 3:4 标准画质 · 纯俄语 (ru-RU)</span>
            </div>
            <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
              <ShieldCheck size={13} /> <span>仅图片成功落盘后扣费 · 同一账号多端在线</span>
            </div>
          </div>
        </div>

        {/* Right 55% Clean Auth Form */}
        <div style={{ padding: '28px 32px', display: 'flex', flexDirection: 'column', justifyContent: 'space-between' }}>
          <div>
            <div style={{ display: 'flex', gap: 8, marginBottom: 20, borderBottom: '1px solid var(--border-hairline)', paddingBottom: 10 }}>
              <button
                type="button"
                onClick={() => { setMode('login'); setError(null); setInfoMsg(null); }}
                className="pill-btn"
                style={{
                  padding: '6px 14px',
                  fontWeight: 600,
                  background: mode === 'login' ? 'var(--brand-pill-bg)' : 'transparent',
                  color: mode === 'login' ? 'var(--brand-pill-text)' : 'var(--text-secondary)',
                }}
              >
                密码登录
              </button>
              <button
                type="button"
                onClick={() => { setMode('register'); setError(null); setInfoMsg(null); setPassword(''); }}
                className="pill-btn"
                style={{
                  padding: '6px 14px',
                  fontWeight: 600,
                  background: mode === 'register' ? 'var(--brand-pill-bg)' : 'transparent',
                  color: mode === 'register' ? 'var(--brand-pill-text)' : 'var(--text-secondary)',
                }}
              >
                手机注册
              </button>
              {mode === 'reset' && (
                <span
                  className="pill-btn"
                  style={{
                    padding: '6px 14px',
                    fontWeight: 600,
                    background: 'var(--brand-pill-bg)',
                    color: 'var(--brand-pill-text)',
                  }}
                >
                  找回密码
                </span>
              )}
            </div>

            <form onSubmit={handleSubmit} style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
              <div>
                <label style={{ display: 'block', fontSize: 12, color: 'var(--text-secondary)', marginBottom: 4 }}>
                  11 位中国大陆手机号
                </label>
                <div style={{ position: 'relative' }}>
                  <Smartphone size={15} style={{ position: 'absolute', left: 12, top: 11, color: 'var(--text-muted)' }} />
                  <input
                    type="tel"
                    maxLength={11}
                    value={phone}
                    onChange={(e) => setPhone(e.target.value)}
                    placeholder="请输入手机号"
                    style={{
                      width: '100%',
                      padding: '8px 12px 8px 34px',
                      borderRadius: 'var(--radius-card)',
                      border: '1px solid var(--border-subtle)',
                      background: 'var(--bg-elevated)',
                    }}
                  />
                </div>
              </div>

              {mode !== 'login' && (
                <div>
                  <label style={{ display: 'block', fontSize: 12, color: 'var(--text-secondary)', marginBottom: 4 }}>
                    阿里云短信验证码
                  </label>
                  <div style={{ display: 'flex', gap: 8 }}>
                    <div style={{ position: 'relative', flex: 1 }}>
                      <KeyRound size={15} style={{ position: 'absolute', left: 12, top: 11, color: 'var(--text-muted)' }} />
                      <input
                        type="text"
                        maxLength={6}
                        value={smsCode}
                        onChange={(e) => setSmsCode(e.target.value.replace(/\D/g, ''))}
                        placeholder="6 位数字验证码"
                        className="tabular-nums"
                        style={{
                          width: '100%',
                          padding: '8px 12px 8px 34px',
                          borderRadius: 'var(--radius-card)',
                          border: '1px solid var(--border-subtle)',
                          background: 'var(--bg-elevated)',
                        }}
                      />
                    </div>
                    <button
                      type="button"
                      disabled={countdown > 0}
                      onClick={handleSendSms}
                      className="pill-btn tabular-nums"
                      style={{
                        padding: '0 14px',
                        border: '1px solid var(--border-subtle)',
                        background: 'var(--bg-elevated)',
                        color: countdown > 0 ? 'var(--text-muted)' : 'var(--brand-primary)',
                        fontWeight: 600,
                        whiteSpace: 'nowrap',
                      }}
                    >
                      {countdown > 0 ? `${countdown}s 后重发` : '获取验证码'}
                    </button>
                  </div>
                </div>
              )}

              <div>
                <label style={{ display: 'block', fontSize: 12, color: 'var(--text-secondary)', marginBottom: 4 }}>
                  {mode === 'reset' ? '设置新密码' : '登录密码'}
                </label>
                <div style={{ position: 'relative' }}>
                  <Lock size={15} style={{ position: 'absolute', left: 12, top: 11, color: 'var(--text-muted)' }} />
                  <input
                    type={showPwd ? 'text' : 'password'}
                    value={password}
                    onChange={(e) => setPassword(e.target.value)}
                    placeholder={mode === 'login' ? '请输入登录密码' : '8-32 位，含字母与数字'}
                    style={{
                      width: '100%',
                      padding: '8px 36px 8px 34px',
                      borderRadius: 'var(--radius-card)',
                      border: '1px solid var(--border-subtle)',
                      background: 'var(--bg-elevated)',
                    }}
                  />
                  <button
                    type="button"
                    onClick={() => setShowPwd((v) => !v)}
                    aria-label="切换密码显示"
                    style={{ position: 'absolute', right: 10, top: 9, color: 'var(--text-muted)' }}
                  >
                    {showPwd ? <EyeOff size={16} /> : <Eye size={16} />}
                  </button>
                </div>
                {mode !== 'login' && (
                  <div
                    style={{
                      fontSize: 11.5,
                      marginTop: 4,
                      color:
                        strength.level === 'strong'
                          ? 'var(--semantic-success)'
                          : strength.level === 'medium'
                            ? 'var(--brand-primary)'
                            : strength.level === 'weak'
                              ? 'var(--semantic-danger)'
                              : 'var(--text-muted)',
                    }}
                  >
                    {strength.label}
                  </div>
                )}
              </div>

              {mode === 'register' && (
                <div>
                  <label style={{ display: 'block', fontSize: 12, color: 'var(--text-secondary)', marginBottom: 4 }}>
                    确认登录密码
                  </label>
                  <input
                    type={showPwd ? 'text' : 'password'}
                    value={confirmPassword}
                    onChange={(e) => setConfirmPassword(e.target.value)}
                    placeholder="请再次输入密码"
                    style={{
                      width: '100%',
                      padding: '8px 12px',
                      borderRadius: 'var(--radius-card)',
                      border: '1px solid var(--border-subtle)',
                      background: 'var(--bg-elevated)',
                    }}
                  />
                </div>
              )}

              {mode === 'login' && (
                <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', fontSize: 12 }}>
                  <label style={{ display: 'flex', alignItems: 'center', gap: 6, color: 'var(--text-secondary)', cursor: 'pointer' }}>
                    <input
                      type="checkbox"
                      checked={rememberPhone}
                      onChange={(e) => setRememberPhone(e.target.checked)}
                    />
                    <span>记住账号（支持多台电脑同时在线）</span>
                  </label>
                  <button
                    type="button"
                    onClick={() => { setMode('reset'); setError(null); setPassword(''); }}
                    style={{ color: 'var(--brand-primary)', fontWeight: 500 }}
                  >
                    忘记密码？
                  </button>
                </div>
              )}

              {mode === 'register' && (
                <label style={{ display: 'flex', alignItems: 'center', gap: 6, fontSize: 12, color: 'var(--text-secondary)', cursor: 'pointer' }}>
                  <input
                    type="checkbox"
                    checked={agreeTerms}
                    onChange={(e) => setAgreeTerms(e.target.checked)}
                  />
                  <span>我已阅读并同意《用户服务协议》与《隐私保护政策》（注册初始额度为 0 张）</span>
                </label>
              )}

              {error && (
                <div role="alert" style={{ fontSize: 12, color: 'var(--semantic-danger)', padding: '6px 10px', borderRadius: 8, background: 'var(--semantic-danger-bg)' }}>
                  {error}
                </div>
              )}
              {infoMsg && (
                <div style={{ fontSize: 12, color: 'var(--semantic-success)', padding: '6px 10px', borderRadius: 8, background: 'var(--semantic-success-bg)' }}>
                  {infoMsg}
                </div>
              )}

              <button
                type="submit"
                disabled={submitting}
                className="gemini-btn-ai"
                style={{ width: '100%', padding: '10px 16px', marginTop: 4 }}
              >
                {submitting
                  ? '处理中...'
                  : mode === 'login'
                    ? '登录进入工作室'
                    : mode === 'register'
                      ? '完成注册并登录'
                      : '重置密码'}
              </button>

              {mode === 'reset' && (
                <button
                  type="button"
                  onClick={() => { setMode('login'); setError(null); }}
                  style={{ fontSize: 12, color: 'var(--text-secondary)', textAlign: 'center' }}
                >
                  返回密码登录
                </button>
              )}
            </form>
          </div>

          <div style={{ fontSize: 11, color: 'var(--text-muted)', textAlign: 'center', marginTop: 12 }}>
            如需生图额度，请登录后在客户端「额度中心」输入外部店铺购买的兑换码核销
          </div>
        </div>
      </div>
    </div>
  );
};
