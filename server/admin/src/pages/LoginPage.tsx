import React, { useState } from 'react';
import { LockOutlined, UserOutlined } from '@ant-design/icons';
import { LoginForm, ProFormText } from '@ant-design/pro-components';
import { Alert, Card, Space, Switch, Typography } from 'antd';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { adminApi } from '@/services/adminApi';
import {
  isMockModeEnabled,
  setAdminSession,
  setMockModeEnabled,
} from '@/services/authStorage';
import { notify } from '@/utils/notify';

export const LoginPage: React.FC = () => {
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  const [mockMode, setMockMode] = useState<boolean>(() => isMockModeEnabled());
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const handleToggleMock = (checked: boolean) => {
    setMockMode(checked);
    setMockModeEnabled(checked);
  };

  const handleSubmit = async (values: { username: string; password: string }) => {
    setErrorMsg(null);
    try {
      const resp = await adminApi.login(values);
      setAdminSession(resp.accessToken, resp.admin);
      notify.success('登录成功');
      const redirect = searchParams.get('redirect') || '/dashboard';
      navigate(redirect, { replace: true });
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '登录失败，请检查账号密码');
    }
  };

  return (
    <div
      style={{
        minHeight: '100vh',
        display: 'flex',
        alignItems: 'center',
        justifyContent: 'center',
        background: '#f0f2f5',
        padding: 24,
      }}
    >
      <Card
        style={{ width: '100%', maxWidth: 420, borderRadius: 12, overflow: 'hidden' }}
        styles={{ body: { padding: '24px 16px 8px' } }}
      >
        <LoginForm
          title="熊掌柜Ozon工具箱"
          subTitle="运营管理后台 · React Ant Design Pro"
          containerStyle={{ padding: 0, width: '100%' }}
          contentStyle={{ width: '100%', maxWidth: 340, margin: '0 auto' }}
          onFinish={handleSubmit}
        >
          {errorMsg ? (
            <Alert type="error" showIcon message={errorMsg} style={{ marginBottom: 16 }} />
          ) : null}
          <ProFormText
            name="username"
            fieldProps={{
              size: 'large',
              prefix: <UserOutlined />,
            }}
            placeholder="管理员账号"
            rules={[{ required: true, message: '请输入管理员账号' }]}
          />
          <ProFormText.Password
            name="password"
            fieldProps={{
              size: 'large',
              prefix: <LockOutlined />,
            }}
            placeholder="登录密码"
            rules={[{ required: true, message: '请输入登录密码' }]}
          />
          <div
            style={{
              display: 'flex',
              justifyContent: 'space-between',
              alignItems: 'center',
              marginBottom: 20,
            }}
          >
            <Space size="small">
              <Switch checked={mockMode} onChange={handleToggleMock} size="small" />
              <Typography.Text type="secondary">开发 Mock 联调模式</Typography.Text>
            </Space>
            {mockMode ? (
              <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                任意非空密码登录
              </Typography.Text>
            ) : null}
          </div>
        </LoginForm>
      </Card>
    </div>
  );
};
