import React, { useEffect } from 'react';
import { App as AntdApp, ConfigProvider } from 'antd';
import zhCN from 'antd/locale/zh_CN';
import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom';
import { AdminLayout } from '@/layouts/AdminLayout';
import { AnnouncementsPage } from '@/pages/AnnouncementsPage';
import { AuditLogsPage } from '@/pages/AuditLogsPage';
import { DashboardPage } from '@/pages/DashboardPage';
import { LoginPage } from '@/pages/LoginPage';
import { PackagesPage } from '@/pages/PackagesPage';
import { PromptsPage } from '@/pages/PromptsPage';
import { ProvidersPage } from '@/pages/ProvidersPage';
import { QuotaLedgerPage } from '@/pages/QuotaLedgerPage';
import { RedemptionCodesPage } from '@/pages/RedemptionCodesPage';
import { ReleasesPage } from '@/pages/ReleasesPage';
import { RunsPage } from '@/pages/RunsPage';
import { SupportGroupsPage } from '@/pages/SupportGroupsPage';
import { UsersPage } from '@/pages/UsersPage';
import { registerMessageApi } from '@/utils/notify';

const AntdMessageBridge: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const { message } = AntdApp.useApp();

  useEffect(() => {
    registerMessageApi(message);
    return () => registerMessageApi(null);
  }, [message]);

  return <>{children}</>;
};

export const AppRoutes: React.FC = () => (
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
