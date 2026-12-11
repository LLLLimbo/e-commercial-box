import React, { lazy, Suspense, useEffect } from 'react';
import { App as AntdApp, ConfigProvider, Spin } from 'antd';
import zhCN from 'antd/locale/zh_CN';
import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom';
import { AdminLayout } from '@/layouts/AdminLayout';
import { registerMessageApi } from '@/utils/notify';

function lazyPage<T extends Record<string, React.ComponentType>>(
  loader: () => Promise<T>,
  exportName: keyof T,
) {
  return lazy(async () => ({ default: (await loader())[exportName] }));
}

const AnnouncementsPage = lazyPage(() => import('@/pages/AnnouncementsPage'), 'AnnouncementsPage');
const AuditLogsPage = lazyPage(() => import('@/pages/AuditLogsPage'), 'AuditLogsPage');
const DashboardPage = lazyPage(() => import('@/pages/DashboardPage'), 'DashboardPage');
const LoginPage = lazyPage(() => import('@/pages/LoginPage'), 'LoginPage');
const PackagesPage = lazyPage(() => import('@/pages/PackagesPage'), 'PackagesPage');
const PromptsPage = lazyPage(() => import('@/pages/PromptsPage'), 'PromptsPage');
const ProvidersPage = lazyPage(() => import('@/pages/ProvidersPage'), 'ProvidersPage');
const QuotaLedgerPage = lazyPage(() => import('@/pages/QuotaLedgerPage'), 'QuotaLedgerPage');
const RedemptionCodesPage = lazyPage(() => import('@/pages/RedemptionCodesPage'), 'RedemptionCodesPage');
const ReleasesPage = lazyPage(() => import('@/pages/ReleasesPage'), 'ReleasesPage');
const RunsPage = lazyPage(() => import('@/pages/RunsPage'), 'RunsPage');
const SupportGroupsPage = lazyPage(() => import('@/pages/SupportGroupsPage'), 'SupportGroupsPage');
const UsersPage = lazyPage(() => import('@/pages/UsersPage'), 'UsersPage');

const AntdMessageBridge: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const { message } = AntdApp.useApp();

  useEffect(() => {
    registerMessageApi(message);
    return () => registerMessageApi(null);
  }, [message]);

  return <>{children}</>;
};

export const AppRoutes: React.FC = () => (
  <Suspense
    fallback={
      <div style={{ padding: 48, textAlign: 'center' }}>
        <Spin size="large" />
      </div>
    }
  >
    <Routes>
      <Route path="/login" element={<LoginPage />} />
      <Route element={<AdminLayout />}>
        <Route path="/" element={<Navigate to="/dashboard" replace />} />
        <Route path="/dashboard" element={<DashboardPage />} />
        <Route path="/users" element={<UsersPage />} />
        <Route path="/quota-ledger" element={<QuotaLedgerPage />} />
        <Route path="/packages" element={<PackagesPage />} />
        <Route path="/redemption-codes" element={<RedemptionCodesPage />} />
        <Route path="/runs" element={<RunsPage />} />
        <Route path="/providers" element={<ProvidersPage />} />
        <Route path="/prompts" element={<PromptsPage />} />
        <Route path="/announcements" element={<AnnouncementsPage />} />
        <Route path="/releases" element={<ReleasesPage />} />
        <Route path="/support-groups" element={<SupportGroupsPage />} />
        <Route path="/audit-logs" element={<AuditLogsPage />} />
      </Route>
      <Route path="*" element={<Navigate to="/dashboard" replace />} />
    </Routes>
  </Suspense>
);

export const App: React.FC = () => (
  <ConfigProvider
    locale={zhCN}
    theme={{
      token: {
        colorBgElevated: '#ffffff',
      },
    }}
  >
    <AntdApp>
      <AntdMessageBridge>
        <BrowserRouter>
          <AppRoutes />
        </BrowserRouter>
      </AntdMessageBridge>
    </AntdApp>
  </ConfigProvider>
);

export default App;
